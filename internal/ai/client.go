package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"arta-api/internal/config"
)

const (
	maxAnswerTokens = 900
	callTimeout     = 90 * time.Second
	maxStream       = 4 << 20
)

// Message is one turn of a conversation, in the format of the model.
type Message struct {
	Role       string     `json:"role"` // system, user, assistant or tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is a function the model wants to have run.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name string `json:"name"`
		// Arguments is a JSON object. The model wrote it, so check its fields.
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool describes a function to the model.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema
}

// Prompt is what one call sends.
type Prompt struct {
	Messages []Message
	Tools    []Tool
	// MustAnswer is for when the model has looked up enough: no more tools.
	MustAnswer bool
	// web searches the web for the last message, with no other tools.
	web bool
}

// Reply is an answer, or the tools to run before there can be one.
type Reply struct {
	Text      string
	ToolCalls []ToolCall
	// Cut is true when the answer reached the length limit.
	Cut   bool
	pages []Page // what a web search found

	Model     string
	Provider  string
	TokensIn  int64
	TokensOut int64
	CostUSD   float64
}

// client speaks the chat completions format of OpenRouter. It checks nothing
// about the user, so only this package can make one.
type client struct {
	cfg  config.AI
	http http.Client
	// pinned means that no provider outside cfg.Providers may answer.
	pinned bool
}

func newClient(cfg config.AI) *client {
	return &client{cfg: cfg, http: http.Client{
		// A redirect would carry the question to an address nobody chose.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type chunk struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Error    *struct {
		Code any `json:"code"`
	} `json:"error"`
	Choices []struct {
		Delta struct {
			Content     string       `json:"content"`
			Annotations []annotation `json:"annotations"`
			ToolCalls   []struct {
				Index int `json:"index"`
				ToolCall
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int64   `json:"prompt_tokens"`
		CompletionTokens int64   `json:"completion_tokens"`
		Cost             float64 `json:"cost"`
	} `json:"usage"`
}

// complete sends p and passes the answer on to onText as it comes in.
// With an error, Reply still says what the call cost. The errors never quote
// the provider: its messages can repeat the question.
func (c *client) complete(ctx context.Context, p Prompt, onText func(string)) (Reply, error) {
	body, err := json.Marshal(c.request(p))
	if err != nil {
		return Reply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Reply{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return Reply{}, refusedBy(res)
	}

	// The cost comes last. Until then, assume the most it can be: no token is
	// shorter than a byte, and max_price caps what each costs.
	reply := Reply{CostUSD: (float64(len(body))*c.cfg.MaxPricePrompt + maxAnswerTokens*c.cfg.MaxPriceCompletion) / 1e6}
	if p.web {
		reply.CostUSD += webPriceUSD
	}
	if err = reply.read(res.Body, onText); err == nil && p.MustAnswer && len(reply.ToolCalls) > 0 {
		err = errors.New("the model asked for a tool again")
	}
	return reply, err
}

// errSpent means that the key or the account has no credit left.
var errSpent = errors.New("the credit is used up")

// refusedBy reads why there is no answer. OpenRouter documents both 402 and 403
// for a key that reached its limit, and uses both for other things too.
func refusedBy(res *http.Response) error {
	var body struct {
		Error struct {
			Message  string `json:"message"`
			Metadata struct {
				LimitSource string `json:"limit_source"`
			} `json:"metadata"`
		} `json:"error"`
	}
	// Whatever cannot be read leaves the status to go by.
	_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body)
	spent := false
	switch source := body.Error.Metadata.LimitSource; res.StatusCode {
	case http.StatusPaymentRequired:
		// Calls that still run hold credit back for a moment.
		spent = source != "openrouter_in_flight_budget"
	case http.StatusForbidden:
		switch source {
		case "openrouter_key_limit", "openrouter_workspace_budget", "openrouter_guardrail_budget":
			spent = true
		case "":
			spent = strings.Contains(strings.ToLower(body.Error.Message), "limit exceeded")
		}
	}
	if spent {
		return fmt.Errorf("the provider answered %d: %w", res.StatusCode, errSpent)
	}
	return fmt.Errorf("the provider answered %d", res.StatusCode)
}

func (c *client) request(p Prompt) map[string]any {
	functions := make([]map[string]any, len(p.Tools))
	for i, tool := range p.Tools {
		functions[i] = map[string]any{"type": "function", "function": map[string]any{
			"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
		}}
	}
	request := map[string]any{
		"model":      c.cfg.Model,
		"messages":   p.Messages,
		"stream":     true,
		"max_tokens": maxAnswerTokens,
		// Thinking counts as output and could use up all of max_tokens.
		"reasoning": map[string]any{"effort": "none"},
		"provider": map[string]any{
			"order":              c.cfg.Providers,
			"allow_fallbacks":    !c.pinned,
			"require_parameters": true,
			"data_collection":    "deny",
			"zdr":                true,
			"max_price":          map[string]float64{"prompt": c.cfg.MaxPricePrompt, "completion": c.cfg.MaxPriceCompletion},
		},
	}
	if len(p.Tools) > 0 {
		request["tools"] = functions
		if p.MustAnswer {
			request["tool_choice"] = "none"
		}
	}
	if p.web {
		// Never "auto": that may choose an engine nobody looked at (ADR 0012).
		request["tools"] = []map[string]any{{"type": "openrouter:web_search", "parameters": map[string]any{
			"engine": "exa", "max_results": maxPages, "max_total_results": maxPages, "max_uses": 1, "max_characters": maxPageText}}}
	}
	return request
}

// read follows the server-sent events up to [DONE].
func (r *Reply) read(body io.Reader, onText func(string)) error {
	var text strings.Builder
	finish, done := "", false
	lines := bufio.NewScanner(io.LimitReader(body, maxStream))
	lines.Buffer(nil, maxStream)
	for !done && lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue // Blank, or a comment that keeps the connection open.
		}
		if data = strings.TrimSpace(data); data == "[DONE]" {
			done = true
			continue
		}
		var part chunk
		if err := json.Unmarshal([]byte(data), &part); err != nil {
			return errors.New("the provider sent something unreadable")
		}
		if part.Model != "" {
			r.Model = part.Model
		}
		if part.Provider != "" {
			r.Provider = part.Provider
		}
		if part.Usage != nil {
			r.TokensIn, r.TokensOut, r.CostUSD = part.Usage.PromptTokens, part.Usage.CompletionTokens, part.Usage.Cost
		}
		if part.Error != nil {
			return fmt.Errorf("the provider stopped with %v", part.Error.Code)
		}
		if len(part.Choices) == 0 {
			continue
		}
		choice := part.Choices[0]
		if choice.FinishReason != "" {
			finish = choice.FinishReason
		}
		for _, a := range choice.Delta.Annotations {
			if page, ok := a.page(); ok && len(r.pages) < maxPages {
				r.pages = append(r.pages, page)
			}
		}
		for _, piece := range choice.Delta.ToolCalls {
			if piece.Index < 0 || piece.Index > len(r.ToolCalls) {
				return errors.New("the provider mixed up the tool calls")
			}
			if piece.Index == len(r.ToolCalls) {
				r.ToolCalls = append(r.ToolCalls, ToolCall{Type: "function"})
			}
			call := &r.ToolCalls[piece.Index]
			if piece.ID != "" {
				call.ID = piece.ID
			}
			if piece.Function.Name != "" {
				call.Function.Name = piece.Function.Name
			}
			call.Function.Arguments += piece.Function.Arguments
		}
		if choice.Delta.Content != "" {
			text.WriteString(choice.Delta.Content)
			if onText != nil {
				onText(choice.Delta.Content)
			}
		}
	}
	r.Text = text.String()
	r.Cut = finish == "length"
	if err := lines.Err(); err != nil {
		return err
	}
	switch {
	case !done:
		return errors.New("the answer broke off")
	case finish != "stop" && finish != "tool_calls" && finish != "length":
		return fmt.Errorf("the answer ended with %q", finish)
	case strings.TrimSpace(r.Text) == "" && len(r.ToolCalls) == 0 && len(r.pages) == 0:
		return fmt.Errorf("the answer is empty, it ended with %q", finish)
	}
	for i := range r.ToolCalls {
		call := &r.ToolCalls[i].Function
		if call.Arguments == "" {
			call.Arguments = "{}"
		}
		var object map[string]any
		if json.Unmarshal([]byte(call.Arguments), &object) != nil || object == nil || call.Name == "" {
			return errors.New("the model asked for a tool in a broken way")
		}
	}
	return nil
}
