package ledger

import (
	"strings"
	"testing"

	"arta-api/internal/analysis"
	"arta-api/internal/period"
)

func TestFactsOfKinds(t *testing.T) {
	names := map[string]string{"food": "Makan"}
	pay := analysis.Transaction{Type: "income", Amount: 5000000, From: analysis.Wallet{Role: "daily"}}
	eat := func(amount int64) analysis.Transaction {
		return analysis.Transaction{Type: "expense", Amount: amount, Bucket: "needs", CategoryID: "food", From: analysis.Wallet{Role: "daily"}}
	}
	text := func(f Facts) string {
		out := ""
		for _, item := range f.Items {
			out += item.Name + ": " + item.Text + "\n"
		}
		return out + strings.Join(f.Limits, "\n")
	}
	now, before := []analysis.Transaction{eat(300000)}, []analysis.Transaction{pay, eat(200000)}
	week := text(factsFrom(now, before, names, period.Week, 7, true))
	if !strings.Contains(week, "Makan: kebutuhan, Rp300.000, naik Rp100.000 dari Rp200.000 di minggu sebelumnya") {
		t.Errorf("week = %s", week)
	}
	// Payday was last week: no news.
	for _, wrong := range []string{"Pemasukan:", "%", "alokasi", "periode"} {
		if strings.Contains(week, wrong) {
			t.Errorf("a week mentions %q: %s", wrong, week)
		}
	}
	year := text(factsFrom(append(now, pay), before, names, period.Year, 365, true))
	if !strings.Contains(year, "Pemasukan: Rp5.000.000, sama dengan tahun sebelumnya") || !strings.Contains(year, "6% dari pemasukan") {
		t.Errorf("year = %s", year)
	}
	if chosen := text(factsFrom(now, nil, names, period.Custom, 28, true)); !strings.Contains(chosen, "Belum ada catatan di rentang sebelumnya") {
		t.Errorf("chosen = %s", chosen)
	}
}
