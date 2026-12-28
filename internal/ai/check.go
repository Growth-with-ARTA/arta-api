package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"arta-api/internal/config"
)

// CheckProvider has one provider answer a made-up question that needs a tool,
// with the same request as a real one. It returns the last reply.
func CheckProvider(ctx context.Context, cfg config.AI, provider string) (Reply, error) {
	cfg.Providers = []string{provider}
	c := newClient(cfg)
	c.pinned = true
	tools := []Tool{{
		Name:        "get_spending_by_category",
		Description: "Total pengeluaran pengguna untuk satu kategori dalam satu bulan, dalam rupiah.",
		Parameters: json.RawMessage(`{"type":"object","additionalProperties":false,
			"properties":{"category":{"type":"string"},"month":{"type":"string","description":"YYYY-MM"}},
			"required":["category","month"]}`),
	}}
	messages := []Message{
		{Role: "system", Content: "Jawab dalam bahasa Indonesia. Angka hanya boleh berasal dari hasil tool. Bulan ini Desember 2026."},
		{Role: "user", Content: "Berapa pengeluaran saya untuk Makan dan Minum bulan ini?"},
	}

	first, err := c.complete(ctx, Prompt{Messages: messages, Tools: tools}, nil)
	if err != nil {
		return first, fmt.Errorf("first call: %w", err)
	}
	if !served(first, provider) {
		return first, fmt.Errorf("answered by %q", first.Provider)
	}
	if len(first.ToolCalls) != 1 || first.ToolCalls[0].Function.Name != tools[0].Name {
		return first, errors.New("the model did not ask for the tool")
	}
	call := first.ToolCalls[0]
	var in struct{ Category, Month string }
	if err := json.Unmarshal([]byte(call.Function.Arguments), &in); err != nil || in.Month != "2026-12" ||
		!strings.Contains(strings.ToLower(in.Category), "makan") {
		return first, fmt.Errorf("the tool got %s", call.Function.Arguments)
	}

	messages = append(messages,
		Message{Role: "assistant", Content: first.Text, ToolCalls: first.ToolCalls},
		Message{Role: "tool", ToolCallID: call.ID, Content: `{"total_rupiah": 1234500}`})
	last, err := c.complete(ctx, Prompt{Messages: messages, Tools: tools}, nil)
	last.CostUSD += first.CostUSD
	switch {
	case err != nil:
		return last, fmt.Errorf("second call: %w", err)
	case !served(last, provider):
		return last, fmt.Errorf("answered by %q", last.Provider)
	case !strings.Contains(strings.NewReplacer(".", "", ",", "").Replace(last.Text), "1234500"):
		return last, fmt.Errorf("the answer misses the number of the tool: %q", last.Text)
	}
	return last, nil
}

// served compares a name like "InferenceNet" with a slug like "inference-net/fp8".
func served(reply Reply, slug string) bool {
	plain := strings.NewReplacer("-", "", " ", "", ".", "")
	name, _, _ := strings.Cut(slug, "/")
	return strings.EqualFold(plain.Replace(reply.Provider), plain.Replace(name))
}
