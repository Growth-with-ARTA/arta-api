// Package period works out the period a day belongs to (docs/02-domain-rules.md).
package period

import (
	"encoding/json"
	"time"
	_ "time/tzdata" // The server image and Windows need not have the zones.
)

// MaxStartDay is the last day of the month a period can start on, because every
// month has it.
const MaxStartDay = 28

// Period runs from Start up to and including End. Both are dates: midnight UTC.
type Period struct {
	Start, End time.Time
}

// Containing returns the period around day that starts on startDay of a month.
func Containing(day time.Time, startDay int) Period {
	month := day.Month()
	if day.Day() < startDay {
		month--
	}
	return Period{
		Start: time.Date(day.Year(), month, startDay, 0, 0, 0, 0, time.UTC),
		End:   time.Date(day.Year(), month+1, startDay-1, 0, 0, 0, 0, time.UTC),
	}
}

// DateIn returns the date that the moment now has in the time zone.
func DateIn(now time.Time, zone string) (time.Time, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, err
	}
	year, month, day := now.In(loc).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC), nil
}

// MarshalJSON writes {"start": "2026-12-25", "end": "2027-01-24"}.
func (p Period) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{
		"start": p.Start.Format(time.DateOnly), "end": p.End.Format(time.DateOnly),
	})
}
