//go:build integration

package chat

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func found(url, title, content string) string {
	return `data: {"choices":[{"delta":{"content":"","annotations":[{"type":"url_citation","url_citation":{"url":"` + url +
		`","title":"` + title + `","content":"` + content + `"}}]}}]}` + "\n\n"
}

func TestWebSearch(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	ask := func(question string) object {
		t.Helper()
		events := e.ask(budi, uuid.NewString(), uuid.NewString(), question)
		last := events[len(events)-1]
		if last.name != "done" {
			t.Fatalf("events = %v", events)
		}
		return last.data["message"].(object)
	}
	const query = "harga Tablet Contoh 8/128 Indonesia"
	question := "Saldo saya 5 juta, berapa harga tablet?"
	searches := 0
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) {
		last := e.sent()[len(e.sent())-1]
		switch {
		case strings.Contains(last, "openrouter:web_search"):
			searches++
			write(w, found("https://www.toko.example/tablet", "Tablet Contoh", "Rp4.300.000 garansi resmi"),
				found("javascript:alert(1)", "Jahat", "Rp1"), found("https://kosong.example", "Kosong", " "), end)
		case strings.Contains(last, `"role":"tool"`) && strings.Contains(question, "lagi"):
			question = ""
			write(w, call("search_web", `{"query":"`+query+` murah"}`)) // after it read a page
		case strings.Contains(last, `"role":"tool"`):
			write(w, text("Sekitar Rp4.300.000 [1]."), end)
		default:
			write(w, call("search_web", `{"query":"`+query+`"}`))
		}
	}

	// Off by default: the tool is not offered, and nothing goes out even when the model asks.
	ask(question)
	if first := e.sent()[0]; searches != 0 || strings.Contains(first, `"name":"search_web"`) || !strings.Contains(first, "belum dinyalakan") {
		t.Fatalf("searched %d times: %s", searches, first)
	}

	e.do(200, "PUT", "/me/ai-consent", budi, object{"enabled": true, "web_search": true})
	before := len(e.sent())
	answer := ask(question)
	sent := e.sent()[before:]
	if searches != 1 || len(sent) != 3 || !strings.Contains(sent[0], `"name":"search_web"`) {
		t.Fatalf("searched %d times in %d requests", searches, len(sent))
	}
	// The search engine gets the words, and nothing of the conversation.
	web := sent[1]
	if !strings.Contains(web, query) || !strings.Contains(web, `"engine":"exa"`) || strings.Contains(web, "Saldo") || strings.Contains(web, "budi") ||
		strings.Contains(web, "asisten") || strings.Count(web, `"role"`) != 2 {
		t.Fatalf("the search = %s", web)
	}
	cited := answer["citations"].([]any)
	if len(cited) != 1 || strings.Contains(sent[2], "javascript") || strings.Contains(sent[2], "kosong.example") {
		t.Fatalf("cited = %v, sent %s", cited, sent[2])
	}
	if c := cited[0].(object); c["kind"] != "web" || c["source_id"] != "https://www.toko.example/tablet" || c["title"] != "Tablet Contoh, toko.example" {
		t.Fatalf("citation = %v", c)
	}

	// A page cannot send the model out again.
	question = "Cari lagi"
	ask(question)
	if searches != 2 || !strings.Contains(e.sent()[len(e.sent())-1], "sudah cukup") {
		t.Fatalf("searched %d times: %s", searches, e.sent()[len(e.sent())-1])
	}

	question = "Harga?"
	if _, err := e.db.Exec(`UPDATE ai_usage SET web_searches = 20`); err != nil {
		t.Fatal(err)
	}
	ask(question)
	if searches != 2 || !strings.Contains(e.sent()[len(e.sent())-1], "Jatah pencarian") {
		t.Fatalf("over the quota: %d", searches)
	}
}
