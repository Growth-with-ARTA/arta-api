package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"arta-api/internal/period"
)

const (
	// EmbeddingModel makes the vectors of the search index. Rows made with
	// another one are replaced (docs/adr/0011).
	EmbeddingModel = "qwen/qwen3-embedding-8b"
	dimensions     = 1024
	// Dearer than the providers of the model ask, in US dollars per million
	// tokens; counted when an answer does not say what it cost.
	embedPrice   = 0.02
	embedTimeout = time.Minute
	// Somebody waits for a question; a search can do without its vector.
	questionTimeout = 5 * time.Second
	maxVectors      = 32 << 20
)

// NotNow reports a refusal that trying again at once cannot help: no key, no
// consent, or no budget left.
func NotNow(err error) bool {
	return errors.Is(err, errOff) || errors.Is(err, errConsent) || errors.Is(err, errBudget) ||
		errors.Is(err, errCredit)
}

// Failed reports that the provider did not answer as it should.
func Failed(err error) bool { return errors.Is(err, errProvider) }

// AsQuestion marks a text as something to search with. The model was trained to
// be told so; what is searched stays as it is.
func AsQuestion(text string) string {
	return "Instruct: Given a question in Indonesian about personal finance records, retrieve the records that answer it\nQuery: " + text
}

// Embed turns what a user asks into a vector to search with. It counts no
// message, because it is part of answering one.
func (q *Question) Embed(ctx context.Context, text string) ([]float32, error) {
	if _, err := q.service.allow(ctx, q.userID); err != nil {
		return nil, err
	}
	short, cancel := context.WithTimeout(ctx, questionTimeout)
	defer cancel()
	vectors, err := q.service.embed(short, q.userID, q.day, []string{AsQuestion(text)})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, errProvider
	}
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

// EmbedFor turns records of a user into vectors, when that user agreed to AI
// and the budget of the month allows it.
func (s *Service) EmbedFor(ctx context.Context, userID string, texts []string) ([][]float32, error) {
	zone, err := s.allow(ctx, userID)
	if err != nil {
		return nil, err
	}
	today, err := period.DateIn(s.now(), zone)
	if err != nil {
		return nil, err
	}
	return s.embed(ctx, userID, today.Format(time.DateOnly), texts)
}

// EmbedShared turns text that ships with ARTA into vectors. It asks no user, so
// never give it anything of one.
func (s *Service) EmbedShared(ctx context.Context, texts []string) ([][]float32, error) {
	if s.cfg.Key == "" {
		return nil, errOff
	}
	if err := s.withinBudget(ctx); err != nil {
		return nil, err
	}
	return s.embed(ctx, "", "", texts)
}

// embed asks the provider, and books what it cost on the day of the user; the
// shared material has no user.
func (s *Service) embed(ctx context.Context, userID, day string, texts []string) ([][]float32, error) {
	start := time.Now()
	vectors, tokens, cost, failed := s.client.embed(ctx, texts)
	s.log.Info("ai embedding", "texts", len(texts), "tokens", tokens, "ok", failed == nil,
		"duration_ms", time.Since(start).Milliseconds())
	if userID != "" && cost > 0 {
		if _, err := s.db.ExecContext(context.WithoutCancel(ctx), `
			INSERT INTO ai_usage (user_id, day, tokens_in, cost_usd) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, day) DO UPDATE SET
				tokens_in = ai_usage.tokens_in + excluded.tokens_in, cost_usd = ai_usage.cost_usd + excluded.cost_usd`,
			userID, day, tokens, cost); err != nil {
			return nil, err
		}
	}
	if failed != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.log.Warn("ai embedding failed", "error", failed)
		return nil, s.refusal(failed)
	}
	s.refused.Store(false)
	return vectors, nil
}

// embed returns one vector per text, in their order. Like complete, its errors
// never quote the provider.
func (c *client) embed(ctx context.Context, texts []string) (vectors [][]float32, tokens int64, cost float64, err error) {
	body, err := json.Marshal(map[string]any{
		"model": EmbeddingModel, "input": texts, "dimensions": dimensions, "encoding_format": "float",
		"provider": map[string]any{"zdr": true, "data_collection": "deny"},
	})
	if err != nil {
		return nil, 0, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, 0, 0, refused(res)
	}
	// From here on the call may have cost money. No token is shorter than a byte.
	cost = float64(len(body)) * embedPrice / 1e6
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage *struct {
			PromptTokens int64   `json:"prompt_tokens"`
			Cost         float64 `json:"cost"`
		} `json:"usage"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxVectors))
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return nil, 0, cost, errors.New("the provider sent something unreadable")
	}
	if out.Usage != nil {
		tokens = out.Usage.PromptTokens
		if out.Usage.Cost > 0 {
			cost = out.Usage.Cost
		}
	}
	vectors = make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(texts) || vectors[d.Index] != nil || len(d.Embedding) != dimensions {
			return nil, tokens, cost, errors.New("the provider sent the wrong vectors")
		}
		vectors[d.Index] = d.Embedding
	}
	if len(out.Data) != len(texts) {
		return nil, tokens, cost, errors.New("the provider left vectors out")
	}
	return vectors, tokens, cost, nil
}
