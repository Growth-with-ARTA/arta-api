package analysis

import (
	"cmp"
	"slices"
	"strings"
)

// Spending answers "where did it go?" for one period.
type Spending struct {
	Total      int64      `json:"total"`      // the needs and the wants together
	Previous   *int64     `json:"previous"`   // null when nothing was recorded then
	Pieces     []Piece    `json:"pieces"`     // percent is of the total here
	Small      Small      `json:"small"`      // what is easy to overlook
	Unrecorded Unrecorded `json:"unrecorded"` // what this answer misses
}

// Small is about the expenses of at most Limit each.
type Small struct {
	Limit int64   `json:"limit"`
	Total int64   `json:"total"`
	Count int     `json:"count"`
	Often []Habit `json:"often"` // the most often first
}

// Habit is a small expense that keeps coming back.
type Habit struct {
	Merchant   string `json:"merchant"` // "" when it is about a whole category
	CategoryID string `json:"category_id"`
	Amount     int64  `json:"amount"`
	Count      int    `json:"count"`
}

const (
	leastSmall  = 50_000
	oftenEnough = 3
	maxHabits   = 10
)

// SmallLimit is 1% of the average income of the closed periods, and at least
// Rp50.000.
func SmallLimit(closed []Summary) int64 {
	var income int64
	for _, s := range closed {
		income += s.Income
	}
	if each := average(income, len(closed)); each != nil {
		return max(leastSmall, *each/100)
	}
	return leastSmall
}

// NewSpending goes through the transactions of a period, the newest first, and
// those of the period before it.
func NewSpending(now, before []Transaction, limit int64) Spending {
	s, unrecorded := Summarize(now)
	out := Spending{Total: s.Needs.Amount + s.Wants.Amount, Pieces: Breakdown(now, before),
		Small: Small{Limit: limit, Often: []Habit{}}, Unrecorded: unrecorded}
	for i := range out.Pieces {
		out.Pieces[i].Percent = percent(out.Pieces[i].Amount, out.Total)
	}
	if len(before) > 0 {
		past, _ := Summarize(before)
		was := past.Needs.Amount + past.Wants.Amount
		out.Previous = &was
	}

	type key struct{ merchant, category string }
	habits := map[key]*Habit{}
	for _, t := range now {
		if t.Type != "expense" || t.Amount > limit {
			continue
		}
		out.Small.Total += t.Amount
		out.Small.Count++
		name := strings.Join(strings.Fields(t.Merchant), " ")
		k := key{merchant: strings.ToLower(name)}
		if name == "" {
			k.category = t.CategoryID
		}
		if habits[k] == nil {
			habits[k] = &Habit{Merchant: name, CategoryID: t.CategoryID}
		}
		habits[k].Amount += t.Amount
		habits[k].Count++
	}
	for _, h := range habits {
		if h.Count >= oftenEnough {
			out.Small.Often = append(out.Small.Often, *h)
		}
	}
	slices.SortFunc(out.Small.Often, func(a, b Habit) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(b.Amount, a.Amount),
			cmp.Compare(a.Merchant, b.Merchant), cmp.Compare(a.CategoryID, b.CategoryID))
	})
	out.Small.Often = out.Small.Often[:min(len(out.Small.Often), maxHabits)]
	return out
}
