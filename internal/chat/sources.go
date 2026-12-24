package chat

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"arta-api/internal/rag"
)

// citation is a source that an answer points to as [n], as it was then.
type citation struct {
	Number int `json:"n"`
	rag.Source
}

// sources numbers what the searches of one answer found. A piece keeps its
// number when it is found again.
type sources []citation

// add returns the result of a search as the model reads it.
func (s *sources) add(found []rag.Source) (string, error) {
	type result struct {
		Number int    `json:"n"`
		Title  string `json:"title"`
		Text   string `json:"text"`
		Times  int    `json:"times,omitempty"`
	}
	results := []result{}
	for _, source := range found {
		i := slices.IndexFunc(*s, func(c citation) bool { return c.Kind == source.Kind && c.ID == source.ID })
		if i < 0 {
			i = len(*s)
			*s = append(*s, citation{i + 1, source})
		}
		r := result{Number: (*s)[i].Number, Title: source.Title, Text: source.Text}
		if source.Times > 1 {
			r.Times = source.Times
		}
		results = append(results, r)
	}
	raw, err := json.Marshal(map[string]any{"results": results})
	return string(raw), err
}

// [1], [1, 3] or [1][3], and the space before.
var marker = regexp.MustCompile(`[ \t]*(?:\[\s*\d+(?:\s*,\s*\d+)*\s*\])+`)

var digits = regexp.MustCompile(`\d+`)

// cite keeps the markers that point at a source, drops the ones the model made
// up, and returns the sources the text uses.
func (s sources) cite(text string) (string, []citation) {
	used := map[int]bool{}
	text = marker.ReplaceAllStringFunc(text, func(found string) string {
		var kept strings.Builder
		for _, part := range digits.FindAllString(found, -1) {
			if n, err := strconv.Atoi(part); err == nil && n >= 1 && n <= len(s) {
				used[n] = true
				kept.WriteString("[" + strconv.Itoa(n) + "]")
			}
		}
		if kept.Len() == 0 {
			return ""
		}
		return found[:strings.IndexByte(found, '[')] + kept.String()
	})
	out := []citation{}
	for _, c := range s {
		if used[c.Number] {
			out = append(out, c)
		}
	}
	return text, out
}
