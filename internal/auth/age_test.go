package auth

import (
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	for _, c := range []struct {
		born, today string
		want        int
	}{
		{"1998-12-24", "2026-12-23", 27},
		{"1998-12-24", "2026-12-24", 28},
		{"2004-02-29", "2026-02-28", 21},
		{"2004-02-29", "2026-03-01", 22},
		{"2004-02-29", "2028-02-29", 24},
	} {
		born, _ := time.Parse(time.DateOnly, c.born)
		today, _ := time.Parse(time.DateOnly, c.today)
		if got := age(born, today); got != c.want {
			t.Errorf("%s on %s = %d, want %d", c.born, c.today, got, c.want)
		}
	}
}
