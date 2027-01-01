package chat

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"arta-api/internal/period"
)

var monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

var (
	isoDay = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	// With a capital: "minggu 3" is a week. A name before a range can be one too.
	dayOfDate = regexp.MustCompile(`\b(Senin|Selasa|Rabu|Kamis|Jumat|Sabtu|Minggu)(,? (?:tanggal )?)(\d{1,2}) (` + strings.Join(monthNames[:], "|") + `)([a-z]*)((?: \d{4})?)( sampai| hingga| ?-)?`)
	heading   = regexp.MustCompile(`(?m)^#{1,6} +`)
	fieldName = regexp.MustCompile(`\b[a-z]+(?:_[a-z0-9]+)+\b`)
)

// putRight corrects what needs no model: Markdown, which the app shows as it
// is, a date as people write it, and the name of the day that a date has.
func putRight(text string, today time.Time) string {
	text = heading.ReplaceAllString(strings.ReplaceAll(text, "**", ""), "")
	text = isoDay.ReplaceAllStringFunc(text, func(found string) string {
		day, err := time.Parse(time.DateOnly, found)
		if err != nil {
			return found
		}
		return fmt.Sprintf("%d %s %d", day.Day(), monthNames[day.Month()-1], day.Year())
	})
	return dayOfDate.ReplaceAllStringFunc(text, func(found string) string {
		m := dayOfDate.FindStringSubmatch(found)
		if m[7] != "" {
			return found
		}
		number, _ := strconv.Atoi(m[3])
		month := time.Month(slices.Index(monthNames[:], m[4]) + 1)
		year, err := strconv.Atoi(strings.TrimSpace(m[6]))
		if err != nil { // the nearest one
			year = today.Year()
			for _, other := range []int{year - 1, year + 1} {
				if apart(today, other, month, number) < apart(today, year, month, number) {
					year = other
				}
			}
		}
		day := time.Date(year, month, number, 0, 0, 0, 0, time.UTC)
		if day.Day() != number {
			return found
		}
		return period.Weekday(day) + strings.TrimPrefix(found, m[1])
	})
}

func apart(today time.Time, year int, month time.Month, day int) time.Duration {
	return today.Sub(time.Date(year, month, day, 0, 0, 0, 0, time.UTC)).Abs()
}

// leaked returns the names of tools and of their fields that an answer uses.
func leaked(answer string, tools []string, results []string) (out []string) {
	for _, name := range fieldName.FindAllString(answer, -1) {
		isField := slices.ContainsFunc(results, func(r string) bool { return json.Valid([]byte(r)) && strings.Contains(r, `"`+name+`":`) })
		if (isField || slices.Contains(tools, name)) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
