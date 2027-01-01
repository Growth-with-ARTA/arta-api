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

// Previous returns the period that ended just before p.
func (p Period) Previous() Period {
	return Period{Start: p.Start.AddDate(0, -1, 0), End: p.Start.AddDate(0, 0, -1)}
}

// Until counts the periods from p up to the one that day belongs to, both
// included. day is not before p.
func (p Period) Until(day time.Time) int {
	last := Containing(day, p.Start.Day()).Start
	return 12*(last.Year()-p.Start.Year()) + int(last.Month()-p.Start.Month()) + 1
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

var weekdays = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

// Weekday is the name of a day, in Indonesian.
func Weekday(day time.Time) string { return weekdays[day.Weekday()] }

// MarshalJSON writes {"start": "2026-12-25", "end": "2027-01-24"}.
func (p Period) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{
		"start": p.Start.Format(time.DateOnly), "end": p.End.Format(time.DateOnly),
	})
}

// Next returns the date that comes every so many units after due. Months keep
// to anchorDay, or to their last day when they are shorter.
func Next(due time.Time, unit string, every, anchorDay int) time.Time {
	switch unit {
	case "day":
		return due.AddDate(0, 0, every)
	case "week":
		return due.AddDate(0, 0, 7*every)
	}
	month := due.Month() + time.Month(every)
	last := time.Date(due.Year(), month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(due.Year(), month, min(anchorDay, last), 0, 0, 0, 0, time.UTC)
}
