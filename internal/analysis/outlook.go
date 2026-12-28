package analysis

import "math"

// Assumptions about a life that does not stand still. They are not a forecast
// (docs/02-domain-rules.md, Perkiraan tujuan).
const (
	ExpectedPriceGrowth = 3.0 // percent per year
	harderPriceGrowth   = 10.0
	harderPause         = 6 // months without saving, such as between two jobs

	// Horizon is how many months ahead a goal is looked for.
	Horizon = 120
)

// Course is one way things can go.
type Course struct {
	PerPeriod   int64   `json:"per_period"`
	Pause       int     `json:"months_without_saving_first"`
	PriceGrowth float64 `json:"price_growth_percent_per_year"`
}

// Harder is the same plan after a setback, and Better with a higher income.
func (c Course) Harder() Course {
	return Course{c.PerPeriod * 3 / 4, max(harderPause, c.Pause), max(harderPriceGrowth, c.PriceGrowth)}
}

func (c Course) Better() Course {
	return Course{c.PerPeriod * 3 / 2, c.Pause, c.PriceGrowth}
}

// Aim is something to save for. The price of a reserve is Fixed.
type Aim struct {
	Target, Saved int64
	Fixed         bool
}

func (a Aim) left(month int, growth float64) int64 {
	target := float64(a.Target)
	if !a.Fixed {
		target *= math.Pow(1+growth/100, float64(month)/12)
	}
	return int64(math.Ceil(target)) - a.Saved
}

// Reach returns in how many months each aim can be paid, one after the other.
// 0 means not within the Horizon, for example because the price runs away.
func Reach(aims []Aim, c Course) []int {
	out := make([]int, len(aims))
	var money int64
	next := 0
	for month := 1; month <= Horizon && next < len(aims); month++ {
		if month > c.Pause {
			money += c.PerPeriod
		}
		for next < len(aims) {
			left := aims[next].left(month, c.PriceGrowth)
			if left > money {
				break
			}
			money -= max(left, 0)
			out[next] = month
			next++
		}
	}
	return out
}
