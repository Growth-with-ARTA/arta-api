package analysis

import (
	"cmp"
	"slices"
)

// Split is an income divided 50/30/20, to compare with and not to obey.
type Split struct {
	Needs   Part `json:"needs"`
	Wants   Part `json:"wants"`
	Savings Part `json:"savings"`
}

// NewSplit divides income. Savings takes what rounding leaves, so the parts add
// up.
func NewSplit(income int64) Split {
	part := func(percent int, amount int64) Part { return Part{Amount: amount, Percent: &percent} }
	needs, wants := (income+1)/2, (3*income+5)/10
	return Split{part(50, needs), part(30, wants), part(20, income-needs-wants)}
}

// Piece is one thing that the needs or the wants consist of.
type Piece struct {
	Kind       string  `json:"kind"`        // "category", "fee" or "debt"
	CategoryID *string `json:"category_id"` // only of a category
	Bucket     string  `json:"bucket"`      // "needs" or "wants"
	Part
	Count    int    `json:"count"`    // how many transactions
	Previous *int64 `json:"previous"` // null when nothing was recorded then
}

// Breakdown lists what makes up the needs and the wants of a period, the
// largest first, next to the period before it. The pieces of a bucket add up to
// that part of the Summary, in both periods.
func Breakdown(now, before []Transaction) []Piece {
	type key struct{ kind, category, bucket string }
	type sum struct {
		amount int64
		count  int
	}
	add := func(transactions []Transaction) map[key]sum {
		sums := map[key]sum{}
		plus := func(k key, amount int64) { sums[k] = sum{sums[k].amount + amount, sums[k].count + 1} }
		for _, t := range transactions {
			if t.Fee > 0 {
				plus(key{"fee", "", "needs"}, t.Fee)
			}
			switch {
			case t.Type == "expense" && t.Bucket == "wants":
				plus(key{"category", t.CategoryID, "wants"}, t.Amount)
			case t.Type == "expense":
				plus(key{"category", t.CategoryID, "needs"}, t.Amount)
			case t.Type == "transfer" && t.To.CountsAsNeed:
				plus(key{"debt", "", "needs"}, t.Amount)
			}
		}
		return sums
	}
	current, previous := add(now), add(before)
	for k := range previous {
		current[k] = sum{current[k].amount, current[k].count} // what stopped is part of the comparison too
	}
	s, _ := Summarize(now)
	out := []Piece{}
	for k, is := range current {
		p := Piece{Kind: k.kind, Bucket: k.bucket, Part: Part{is.amount, percent(is.amount, s.Income)}, Count: is.count}
		if k.kind == "category" {
			p.CategoryID = &k.category
		}
		if len(before) > 0 {
			was := previous[k].amount
			p.Previous = &was
		}
		out = append(out, p)
	}
	tie := func(p Piece) (was int64, id string) {
		if p.Previous != nil {
			was = *p.Previous
		}
		if p.CategoryID != nil {
			id = *p.CategoryID
		}
		return was, id
	}
	slices.SortFunc(out, func(a, b Piece) int {
		wasA, idA := tie(a)
		wasB, idB := tie(b)
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(wasB, wasA), cmp.Compare(a.Kind, b.Kind), cmp.Compare(idA, idB))
	})
	return out
}
