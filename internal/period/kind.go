package period

import "time"

// Kind is what sort of days an insight covers.
type Kind string

// Month is the period of the user, which can start on another day than the 1st.
const (
	Week   Kind = "week" // Monday to Sunday
	Month  Kind = "month"
	Year   Kind = "year"   // January to December
	Custom Kind = "custom" // any days, chosen by the user
)

// Around returns the week, month or year that day belongs to. Only a month
// looks at startDay.
func (k Kind) Around(day time.Time, startDay int) Period {
	switch k {
	case Week:
		monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		return Period{Start: monday, End: monday.AddDate(0, 0, 6)}
	case Year:
		return Period{
			Start: time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC),
			End:   time.Date(day.Year(), 12, 31, 0, 0, 0, 0, time.UTC),
		}
	}
	return Containing(day, startDay)
}

// Before returns what p is compared to: the one just before it, and for chosen
// days as many days.
func (k Kind) Before(p Period) Period {
	switch k {
	case Month:
		return p.Previous()
	case Year:
		return Period{Start: p.Start.AddDate(-1, 0, 0), End: p.Start.AddDate(0, 0, -1)}
	}
	return Period{Start: p.Start.AddDate(0, 0, -p.Days()), End: p.Start.AddDate(0, 0, -1)}
}

// Days counts the days of p, both ends included.
func (p Period) Days() int { return int(p.End.Sub(p.Start)/(24*time.Hour)) + 1 }
