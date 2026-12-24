package period

import (
	"encoding/json"
	"testing"
	"time"
)

func TestContaining(t *testing.T) {
	for _, tt := range []struct {
		day        string
		startDay   int
		start, end string
	}{
		{"2026-12-01", 1, "2026-12-01", "2026-12-31"},
		{"2026-12-31", 1, "2026-12-01", "2026-12-31"},
		{"2027-02-15", 1, "2027-02-01", "2027-02-28"},
		{"2028-02-29", 1, "2028-02-01", "2028-02-29"},
		{"2026-12-28", 28, "2026-12-28", "2027-01-27"},
		{"2026-12-27", 28, "2026-11-28", "2026-12-27"},
		{"2027-01-01", 28, "2026-12-28", "2027-01-27"},
		{"2027-02-28", 28, "2027-02-28", "2027-03-27"},
		{"2027-03-01", 28, "2027-02-28", "2027-03-27"},
		{"2026-12-31", 25, "2026-12-25", "2027-01-24"},
		{"2027-01-24", 25, "2026-12-25", "2027-01-24"},
		{"2027-01-25", 25, "2027-01-25", "2027-02-24"},
		{"2027-03-31", 28, "2027-03-28", "2027-04-27"},
	} {
		day, err := time.Parse(time.DateOnly, tt.day)
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(Containing(day, tt.startDay))
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"end":"` + tt.end + `","start":"` + tt.start + `"}`; string(got) != want {
			t.Errorf("%s from day %d = %s, want %s", tt.day, tt.startDay, got, want)
		}
	}
}

// Every day belongs to exactly one period, and periods touch without a gap.
func TestPeriodsTile(t *testing.T) {
	for startDay := 1; startDay <= MaxStartDay; startDay++ {
		day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		previous := Containing(day, startDay)
		for ; day.Year() < 2029; day = day.AddDate(0, 0, 1) {
			p := Containing(day, startDay)
			if day.Before(p.Start) || day.After(p.End) || p.Start.Day() != startDay {
				t.Fatalf("%v is outside %v", day, p)
			}
			if p != previous && !p.Start.Equal(previous.End.AddDate(0, 0, 1)) {
				t.Fatalf("gap between %v and %v", previous, p)
			}
			previous = p
		}
	}
}

func TestDateInJakartaMidnight(t *testing.T) {
	for moment, want := range map[string]string{
		"2026-12-31T16:59:59Z": "2026-12-31",
		"2026-12-31T17:00:00Z": "2027-01-01",
	} {
		now, err := time.Parse(time.RFC3339, moment)
		if err != nil {
			t.Fatal(err)
		}
		day, err := DateIn(now, "Asia/Jakarta")
		if err != nil || day.Format(time.DateOnly) != want {
			t.Errorf("%s in Jakarta = %v %v, want %s", moment, day, err, want)
		}
	}
}

func TestNext(t *testing.T) {
	for _, tt := range []struct {
		due    string
		unit   string
		every  int
		anchor int
		want   string
	}{
		{"2026-12-31", "day", 1, 31, "2027-01-01"},
		{"2026-12-25", "week", 2, 25, "2027-01-08"},
		{"2026-12-25", "month", 1, 25, "2027-01-25"},
		// The 31st stays the 31st, also after a shorter month.
		{"2027-01-31", "month", 1, 31, "2027-02-28"},
		{"2027-02-28", "month", 1, 31, "2027-03-31"},
		{"2028-01-31", "month", 1, 31, "2028-02-29"},
		{"2027-03-31", "month", 1, 31, "2027-04-30"},
		{"2026-11-30", "month", 3, 30, "2027-02-28"},
		{"2028-02-29", "month", 12, 29, "2029-02-28"},
		{"2026-12-31", "month", 365, 31, "2057-05-31"},
	} {
		due, err := time.Parse(time.DateOnly, tt.due)
		if err != nil {
			t.Fatal(err)
		}
		if got := Next(due, tt.unit, tt.every, tt.anchor).Format(time.DateOnly); got != tt.want {
			t.Errorf("%s + %d %s = %s, want %s", tt.due, tt.every, tt.unit, got, tt.want)
		}
	}
}

func TestPreviousAndUntil(t *testing.T) {
	date := func(text string) time.Time {
		day, err := time.Parse(time.DateOnly, text)
		if err != nil {
			t.Fatal(err)
		}
		return day
	}
	p := Containing(date("2027-01-10"), 25) // 25 December to 24 January
	if before := p.Previous(); !before.Start.Equal(date("2026-11-25")) || !before.End.Equal(date("2026-12-24")) {
		t.Errorf("previous = %+v", before)
	}
	for day, want := range map[string]int{"2027-01-10": 1, "2027-01-24": 1, "2027-01-25": 2, "2027-12-25": 13} {
		if got := p.Until(date(day)); got != want {
			t.Errorf("until %s = %d, want %d", day, got, want)
		}
	}
}
