//go:build integration

package chat

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The costs come in over three messages, the sum comes from the server, and the
// answer needs no second try. In between ARTA doubted a figure of its own.
func TestPictureOfTheMonth(t *testing.T) {
	e := setup(t, nil)
	mira := e.token("mira")
	e.bills(mira)
	conversation := uuid.NewString()
	say := func(question string, answers ...string) []event {
		t.Helper()
		before := len(e.sent())
		e.respond = func(n int, w http.ResponseWriter, _ *http.Request) { write(w, answers[n-before-1]) }
		return e.ask(mira, conversation, uuid.NewString(), question)
	}
	last := func() string { sent := e.sent(); return sent[len(sent)-1] }

	first := say("Sebulan saya habis bensin 120rb dan makan 600rb.", text("Jadi Rp720.000.")+end, text("Jadi Rp720.000.")+end)
	if got := first[len(first)-1].data["message"].(object)["content"].(string); !strings.Contains(got, "Periksa lagi Rp720.000") ||
		!strings.Contains(last(), "panggil calculate_money_left") {
		t.Fatalf("first = %s", got)
	}
	say("Oh iya, ada iuran warga 30rb juga bulan ini.", text("Baik.")+end)
	if strings.Contains(last(), "Periksa lagi") || !strings.Contains(last(), "Jadi Rp720.000.") {
		t.Fatalf("ARTA reads its own warning: %s", last())
	}

	const costs = `{"costs":[{"name":"bensin","amount":120000,"per":"month","living":true},{"name":"makan","amount":600000,"per":"month","living":true},{"name":"iuran warga","amount":%d,"per":"once"}]}`
	const answer = "Sisa Anda Rp3.555.000 dari Rp8.600.000, setelah Paylater Rp850.000, kuota Rp45.000, kebutuhan harian Rp720.000, iuran Rp30.000, dan Rp3.400.000 untuk periode berikutnya."
	events := say("Jadi gambaran keuangan saya bulan ini bagaimana? Sisa berapa?", call("calculate_money_left", fmt.Sprintf(costs, 30000)), text(answer)+end)
	if got := events[len(events)-1].data["message"].(object)["content"]; names(events) != "tool token done" || got != answer {
		t.Fatalf("%s: %v\n%s", names(events), got, last())
	}

	// An amount that nobody wrote is refused, and does not become known by that.
	events = say("Kalau ada biaya lain?", call("calculate_money_left", fmt.Sprintf(costs, 77000)), text("Jadi Rp77.000.")+end, text("Berapa biayanya?")+end)
	if names(events) != "tool token tool token done" || !strings.Contains(last(), "tidak ditulis pengguna: iuran warga.") {
		t.Fatalf("%s: %s", names(events), last())
	}
}

// An answer that speaks of a proposal without one gets another try. After that
// the server says how it is.
func TestProposalsAreThere(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	say := func(answers ...string) object {
		t.Helper()
		before := len(e.sent())
		e.respond = func(n int, w http.ResponseWriter, _ *http.Request) { write(w, answers[n-before-1]) }
		events := e.ask(budi, uuid.NewString(), uuid.NewString(), "Ingat ya, gaji akhir bulan untuk bulan berikutnya.")
		return events[len(events)-1].data["message"].(object)
	}
	const claim = "Baik. Hal itu saya usulkan, periksa di bawah jawaban."
	got := say(text(claim)+end, call("propose_memory", `{"facts":["Gaji akhir bulan dipakai untuk bulan berikutnya."]}`), text(claim)+end)
	if len(got["memories"].([]any)) != 1 || got["content"] != claim {
		t.Errorf("after the second try: %v", got)
	}
	got = say(text(claim)+end, text(claim)+end)
	if len(got["memories"].([]any)) != 0 || got["content"] != `Baik.

Hal yang perlu diingat belum tersimpan. Anda bisa menambahkannya di Akun, "Privasi dan AI", "Yang ARTA tahu tentang Anda".` {
		t.Errorf("without one: %v", got)
	}
}

// The long rules about goals and loans come along only when they are needed.
func TestRulesForDeciding(t *testing.T) {
	e := setup(t, nil)
	budi := e.user("budi")
	const rule = "Aturan untuk keinginan, urutan, dan pinjaman"
	for tool, want := range map[string]bool{"get_goals": true, "get_spending_by_category": false} {
		before := len(e.sent())
		e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
			if n == before+1 {
				write(w, call(tool, "{}"))
				return
			}
			write(w, text("**Baik.**"), end)
		}
		events := e.ask(budi, uuid.NewString(), uuid.NewString(), "Apa dulu?")
		if got := events[len(events)-1].data["message"].(object)["content"]; got != "Baik." {
			t.Errorf("content = %v", got)
		}
		if sent := e.sent()[before:]; strings.Contains(sent[0], rule) || strings.Contains(sent[1], rule) != want {
			t.Errorf("%s: the rules are in the wrong request", tool)
		}
	}
}

// What ARTA proposes is nothing until the user saves it. Then it is in every
// conversation, and of nobody else.
func TestMemories(t *testing.T) {
	e := setup(t, nil)
	budi, ada := e.user("budi"), e.user("ada")
	e.respond = func(n int, w http.ResponseWriter, _ *http.Request) {
		if n == 1 {
			write(w, call("propose_memory", `{"facts":["Anda mengirim Rp400.000 ke orang tua tiap bulan."],"living_costs":[600000,120000]}`))
			return
		}
		write(w, text("Usulannya ada di bawah."), end)
	}
	conversation := uuid.NewString()
	events := e.ask(budi, conversation, uuid.NewString(), "Ingat ya, tiap bulan saya kirim 400rb ke orang tua. Makan 600rb dan bensin 120rb.")
	proposed := events[len(events)-1].data["message"].(object)["memories"].([]any)
	if len(proposed) != 2 || proposed[1].(object)["kind"] != "living_cost" || proposed[1].(object)["amount"] != 720000.0 {
		t.Fatalf("proposed = %v", proposed)
	}
	stored := e.do(200, "GET", "/conversations/"+conversation+"/messages", budi, nil)["items"].([]any)
	if fmt.Sprint(stored[1].(object)["memories"]) != fmt.Sprint(proposed) || fmt.Sprint(stored[0].(object)["memories"]) != "[]" {
		t.Fatalf("stored = %v", stored)
	}
	list := func(token string) []any { return e.do(200, "GET", "/memories", token, nil)["items"].([]any) }
	if len(list(budi)) != 0 {
		t.Fatal("saved without being asked")
	}

	fact := proposed[0].(object)
	body := object{"id": fact["id"], "content": fact["content"]}
	e.do(201, "POST", "/memories", budi, body)
	e.do(200, "POST", "/memories", budi, body) // the answer got lost
	if got := list(budi); len(got) != 1 || got[0].(object)["content"] != fact["content"] {
		t.Fatalf("list = %v", got)
	}
	ask := func(token string) string {
		e.ask(token, uuid.NewString(), uuid.NewString(), "Halo?")
		sent := e.sent()
		return sent[len(sent)-1]
	}
	if got := ask(budi); !strings.Contains(got, "ke orang tua tiap bulan. (disimpan ") {
		t.Fatalf("not in the next conversation: %s", got)
	}
	if got := ask(ada); strings.Contains(got, "orang tua") {
		t.Fatal("Ada's provider got it")
	}

	path := "/memories/" + fact["id"].(string)
	e.do(404, "PATCH", path, ada, object{"content": "Milik Ada"})
	e.do(404, "DELETE", path, ada, nil)
	if len(list(ada)) != 0 {
		t.Fatal("Ada sees it")
	}
	for _, content := range []string{"", "  ", strings.Repeat("a", 201), "Kartu 4111 1111 1111 1111"} {
		e.do(422, "PATCH", path, budi, object{"content": content})
		e.do(422, "POST", "/memories", budi, object{"id": uuid.NewString(), "content": content})
	}
	if got := e.do(200, "PATCH", path, budi, object{"content": " Anda mengirim  Rp500.000. "}); got["content"] != "Anda mengirim Rp500.000." {
		t.Fatalf("changed = %v", got)
	}
	for range maxMemories - 1 {
		e.do(201, "POST", "/memories", budi, object{"id": uuid.NewString(), "content": "Hal lain."})
	}
	if full := e.do(409, "POST", "/memories", budi, object{"id": uuid.NewString(), "content": "Satu lagi."}); full["error"].(object)["code"] != "memories_full" {
		t.Fatalf("full = %v", full)
	}
	e.do(204, "DELETE", path, budi, nil)
	e.do(404, "DELETE", path, budi, nil)
	for _, route := range e.router.Routes() {
		if strings.Contains(route.Path, "/memories") {
			e.do(401, route.Method, strings.Replace(strings.TrimPrefix(route.Path, "/api/v1"), ":id", fact["id"].(string), 1), "", object{})
		}
	}

	// An app that cannot show a proposal does not get one promised.
	e.respond = func(_ int, w http.ResponseWriter, _ *http.Request) { write(w, text("Halo."), end) }
	res := e.send(t.Context(), "POST", "/conversations/"+uuid.NewString()+"/messages", ada, object{"id": uuid.NewString(), "content": "Ingat ini."})
	if _, err := io.Copy(io.Discard, res.Body); err != nil || res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	if sent := e.sent(); strings.Contains(sent[len(sent)-1], memoryTool) {
		t.Fatal("an older app is offered memories")
	}
}
