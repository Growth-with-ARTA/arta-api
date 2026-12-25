package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"arta-api/internal/config"
)

// fake is a provider that answers every call with the next of its streams and
// repeats the last one.
type fake struct {
	config.AI
	calls  atomic.Int64
	last   atomic.Pointer[string] // the last request body
	header http.Header
}

func newFake(t *testing.T, streams ...string) *fake {
	t.Helper()
	f := &fake{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(f.calls.Add(1))
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		f.last.Store(&body)
		f.header = r.Header
		stream := streams[min(n, len(streams))-1]
		if code, found := strings.CutPrefix(stream, "status "); found {
			var status int
			_, _ = fmt.Sscan(code, &status)
			_, body, given := strings.Cut(code, " ")
			if !given {
				body = `{"error": {"message": "the question was: rahasia"}}`
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream)
	}))
	t.Cleanup(server.Close)
	f.AI = config.AI{BaseURL: server.URL, Key: "test-key", Model: "test/model", Providers: []string{"cohere/fp8", "cloudflare"},
		MaxPricePrompt: 0.30, MaxPriceCompletion: 1.20, UserDailyMessages: 3, MonthlyBudget: 5}
	return f
}

const (
	usage = `data: {"choices":[{"delta":{"content":""},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":8,"cost":0.0000076}}` + "\n\n"
	done  = "data: [DONE]\n\n"
)

var halo = Prompt{Messages: []Message{{Role: "user", Content: "Halo"}}}

func delta(content, finish string) string {
	text, _ := json.Marshal(content)
	return `data: {"model":"test/model","provider":"Cohere","choices":[{"delta":{"content":` + string(text) + `},"finish_reason":"` + finish + `"}]}` + "\n\n"
}

// toolCall comes in pieces, as providers send it.
func toolCall(name, arguments string) string {
	half := len(arguments) / 2
	first, _ := json.Marshal(arguments[:half])
	second, _ := json.Marshal(arguments[half:])
	return `data: {"provider":"Cohere","choices":[{"delta":{"content":null,"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"` + name + `","arguments":""}}]}}]}` + "\n\n" +
		`data: {"provider":"Cohere","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":` + string(first) + `}}]}}]}` + "\n\n" +
		`data: {"provider":"Cohere","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":` + string(second) + `}}]},"finish_reason":"tool_calls"}]}` + "\n\n" + done
}

func TestComplete(t *testing.T) {
	answer := ": OPENROUTER PROCESSING\n\n" + delta("Rp18.000 ", "") + delta("untuk kopi ☕.", "stop") + usage + done
	tests := []struct {
		name, stream string
		text         string
		tool         string
		cut, wantErr bool
	}{
		{name: "text", stream: answer, text: "Rp18.000 untuk kopi ☕."},
		{name: "windows line ends", stream: strings.ReplaceAll(answer, "\n", "\r\n"), text: "Rp18.000 untuk kopi ☕."},
		{name: "tool call in pieces", stream: toolCall("get_goals", `{"a": "b"}`), tool: `{"a": "b"}`},
		{name: "tool call without arguments", stream: toolCall("get_goals", ""), tool: "{}"},
		{name: "cut off at the limit", stream: delta("Panjang", "length") + done, text: "Panjang", cut: true},
		{name: "only thinking, no answer", stream: delta("", "length") + done, wantErr: true},
		{name: "empty", stream: delta("", "stop") + done, wantErr: true},
		{name: "broken off", stream: delta("Rp18", ""), wantErr: true},
		{name: "filtered", stream: delta("Rp18", "content_filter") + done, wantErr: true},
		{name: "error in the stream", stream: delta("Rp18", "") + `data: {"error":{"code":502,"message":"rahasia"},"choices":[{"delta":{"content":""},"finish_reason":"error"}]}` + "\n\n", wantErr: true},
		{name: "unreadable", stream: "data: {oops\n\n", wantErr: true},
		{name: "broken arguments", stream: toolCall("get_goals", `{"a": `), wantErr: true},
		{name: "arguments that are no object", stream: toolCall("get_goals", `null`), wantErr: true},
		{name: "refused", stream: "status 403", wantErr: true},
		{name: "redirected", stream: "status 307", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, tt.stream)
			var heard strings.Builder
			reply, err := newClient(f.AI).complete(context.Background(), Prompt{Messages: []Message{{Role: "user", Content: "rahasia"}}},
				func(piece string) { heard.WriteString(piece) })
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				if strings.Contains(err.Error(), "rahasia") {
					t.Fatalf("the error quotes the provider: %v", err)
				}
				return
			}
			if reply.Text != tt.text || heard.String() != tt.text || reply.Cut != tt.cut || reply.Provider != "Cohere" {
				t.Fatalf("reply = %+v, heard %q", reply, heard.String())
			}
			if tt.tool != "" && (len(reply.ToolCalls) != 1 || reply.ToolCalls[0].Function.Arguments != tt.tool || reply.ToolCalls[0].ID != "call_1") {
				t.Fatalf("tool calls = %+v", reply.ToolCalls)
			}
		})
	}
}

func TestSpent(t *testing.T) {
	source := func(name string) string {
		return `{"error":{"message":"rahasia","metadata":{"limit_source":"` + name + `"}}}`
	}
	for answer, want := range map[string]bool{
		"402":                                   true,
		"402 " + source("openrouter_key_limit"): true,
		"402 " + source("openrouter_in_flight_budget"):                   false,
		"403 " + source("openrouter_key_limit"):                          true,
		"403 " + source("openrouter_guardrail_budget"):                   true,
		`403 {"error":{"message":"Key limit exceeded (weekly limit)."}}`: true,
		`403 {"error":{"message":"Request blocked"}}`:                    false,
		"403 <html>":                            false,
		"429 " + source("openrouter_key_limit"): false,
		"500":                                   false,
	} {
		c := newClient(newFake(t, "status "+answer).AI)
		_, asked := c.complete(context.Background(), halo, nil)
		_, _, _, embedded := c.embed(context.Background(), []string{"Halo"})
		for _, err := range []error{asked, embedded} {
			if err == nil || errors.Is(err, errSpent) != want || strings.Contains(err.Error(), "rahasia") {
				t.Errorf("%s: %v, want spent = %v", answer, err, want)
			}
		}
	}
}

func TestCost(t *testing.T) {
	ask := func(stream string) float64 {
		reply, _ := newClient(newFake(t, stream).AI).complete(context.Background(), halo, nil)
		return reply.CostUSD
	}
	if cost := ask(delta("Halo", "stop") + usage + done); cost != 0.0000076 {
		t.Errorf("known cost = %v", cost)
	}
	// 900 tokens at 1.20 per million, and the request.
	if cost := ask(delta("Halo", "")); cost < 0.00108 || cost > 0.0015 {
		t.Errorf("assumed cost = %v", cost)
	}
	if cost := ask("status 429"); cost != 0 {
		t.Errorf("cost of a refusal = %v", cost)
	}
}

// What docs/06-ai-rag.md promises about every request.
func TestRequest(t *testing.T) {
	f := newFake(t, delta("Halo", "stop")+usage+done)
	if _, err := newClient(f.AI).complete(context.Background(), halo, nil); err != nil {
		t.Fatal(err)
	}
	var body struct {
		MaxTokens int `json:"max_tokens"`
		Reasoning struct{ Effort string }
		Provider  struct {
			Order             []string
			AllowFallbacks    bool   `json:"allow_fallbacks"`
			RequireParameters bool   `json:"require_parameters"`
			DataCollection    string `json:"data_collection"`
			ZDR               bool
			MaxPrice          map[string]float64 `json:"max_price"`
		}
	}
	if err := json.Unmarshal([]byte(*f.last.Load()), &body); err != nil {
		t.Fatal(err)
	}
	p := body.Provider
	if !p.ZDR || p.DataCollection != "deny" || !p.RequireParameters || !p.AllowFallbacks || p.Order[0] != "cohere/fp8" ||
		p.MaxPrice["prompt"] != 0.30 || p.MaxPrice["completion"] != 1.20 || body.MaxTokens != 900 || body.Reasoning.Effort != "none" {
		t.Fatalf("request = %s", *f.last.Load())
	}
	if f.header.Get("Authorization") != "Bearer test-key" {
		t.Fatal("no key")
	}
}

func TestMustAnswer(t *testing.T) {
	f := newFake(t, delta("Halo", "stop")+usage+done, toolCall("get_goals", "{}"))
	p := halo
	p.Tools, p.MustAnswer = []Tool{{Name: "get_goals", Parameters: json.RawMessage("{}")}}, true
	if _, err := newClient(f.AI).complete(context.Background(), p, nil); err != nil || !strings.Contains(*f.last.Load(), `"tool_choice":"none"`) {
		t.Fatalf("err = %v, request = %s", err, *f.last.Load())
	}
	if _, err := newClient(f.AI).complete(context.Background(), p, nil); err == nil {
		t.Fatal("a tool is no answer")
	}
}

func TestCheckProvider(t *testing.T) {
	good := toolCall("get_spending_by_category", `{"category": "Makan & Minum", "month": "2026-12"}`)
	number := delta("Totalnya Rp1.234.500.", "stop") + usage + done
	for _, tt := range []struct {
		name, provider string
		streams        []string
		wantErr        bool
	}{
		{name: "works", provider: "cohere/fp8", streams: []string{good, number}},
		{name: "answered by another", provider: "cloudflare", streams: []string{good, number}, wantErr: true},
		{name: "no tool", provider: "cohere/fp8", streams: []string{number}, wantErr: true},
		{name: "wrong month", provider: "cohere/fp8", streams: []string{toolCall("get_spending_by_category", `{"category": "Makan", "month": "2025-12"}`), number}, wantErr: true},
		{name: "made-up number", provider: "cohere/fp8", streams: []string{good, delta("Rp2.000.000", "stop") + done}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, tt.streams...)
			if _, err := CheckProvider(context.Background(), f.AI, tt.provider); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !strings.Contains(*f.last.Load(), `"allow_fallbacks":false`) {
				t.Fatal("another provider could have answered")
			}
		})
	}
	if !served(Reply{Provider: "InferenceNet"}, "inference-net/fp8") {
		t.Fatal("InferenceNet is inference-net")
	}
}
