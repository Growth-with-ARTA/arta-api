package period

import (
	"testing"
	"time"
)

func TestKind(t *testing.T) {
	date := func(text string) time.Time { day, _ := time.Parse(time.DateOnly, text); return day }
	text := func(p Period) string { return p.Start.Format(time.DateOnly) + " " + p.End.Format(time.DateOnly) }
	for _, tt := range []struct {
		kind                Kind
		day, around, before string
	}{
		{Week, "2026-12-21", "2026-12-21 2026-12-27", "2026-12-14 2026-12-20"}, // a Monday
		{Week, "2026-12-27", "2026-12-21 2026-12-27", "2026-12-14 2026-12-20"}, // a Sunday
		{Week, "2027-01-01", "2026-12-28 2027-01-03", "2026-12-21 2026-12-27"},
		{Month, "2027-01-10", "2026-12-25 2027-01-24", "2026-11-25 2026-12-24"},
		{Year, "2026-12-31", "2026-01-01 2026-12-31", "2025-01-01 2025-12-31"},
		{Year, "2029-01-01", "2029-01-01 2029-12-31", "2028-01-01 2028-12-31"}, // after a leap year
	} {
		p := tt.kind.Around(date(tt.day), 25)
		if got := text(p); got != tt.around {
			t.Errorf("%s around %s = %s, want %s", tt.kind, tt.day, got, tt.around)
		}
		if got := text(tt.kind.Before(p)); got != tt.before {
			t.Errorf("before %s %s = %s, want %s", tt.kind, tt.around, got, tt.before)
		}
	}
	chosen := Period{date("2028-02-28"), date("2028-03-01")}
	if got := text(Custom.Before(chosen)); chosen.Days() != 3 || got != "2028-02-25 2028-02-27" {
		t.Errorf("%d days, before = %s", chosen.Days(), got)
	}
	day := Period{date("2026-12-25"), date("2026-12-25")}
	if got := text(Custom.Before(day)); got != "2026-12-24 2026-12-24" {
		t.Errorf("before a day = %s", got)
	}
}
