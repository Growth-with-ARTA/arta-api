//go:build integration

package testdb

import (
	"encoding/json"
	"hash/fnv"
	"net/http"
	"strings"
	"unicode"
)

// Embeddings answers a request for vectors like a provider would, with vectors
// that are close when two texts share words. It returns the texts it got.
func Embeddings(w http.ResponseWriter, body []byte) []string {
	var in struct {
		Input []string `json:"input"`
	}
	_ = json.Unmarshal(body, &in)
	data := []map[string]any{}
	for i, text := range in.Input {
		vector := make([]float32, 1024)
		vector[0] = 0.001 // no text has a zero vector
		for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			h := fnv.New32a()
			_, _ = h.Write([]byte(word))
			vector[h.Sum32()%1024]++
		}
		data = append(data, map[string]any{"index": i, "embedding": vector})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "usage": map[string]any{"prompt_tokens": 10, "cost": 0.000001}})
	return in.Input
}
