package analysis

import "math"

// Scenario is what a simulation assumes. The deposits come at the end of each
// month, and the return is added every month.
type Scenario struct {
	Initial          int64   `json:"initial"`
	Monthly          int64   `json:"monthly"`
	ReturnPercent    float64 `json:"return_percent"` // per year
	Years            int     `json:"years"`
	InflationPercent float64 `json:"inflation_percent"` // per year
}

// Growth is where a Scenario stands after a number of years. Value is always
// Deposits and Gain together.
type Growth struct {
	Year     int   `json:"year"`
	Deposits int64 `json:"deposits"` // with the initial one
	Gain     int64 `json:"gain"`
	Value    int64 `json:"value"`
	Real     int64 `json:"real_value"` // what Value buys at the prices of today
}

// Compound works out every year of s, or nil when one of them does not stay
// below limit.
func Compound(s Scenario, limit int64) []Growth {
	rate := s.ReturnPercent / 100 / 12
	out := make([]Growth, 0, s.Years)
	for year := 1; year <= s.Years; year++ {
		months := float64(12 * year)
		// (1+rate)^months - 1, which stays exact for a very small rate.
		grown := math.Expm1(months * math.Log1p(rate))
		perDeposit := months
		if rate > 0 {
			perDeposit = grown / rate
		}
		value := float64(s.Initial)*(1+grown) + float64(s.Monthly)*perDeposit
		if value >= float64(limit) {
			return nil
		}
		g := Growth{Year: year, Deposits: s.Initial + s.Monthly*int64(12*year), Value: int64(math.Round(value))}
		g.Gain = g.Value - g.Deposits
		g.Real = int64(math.Round(value / math.Pow(1+s.InflationPercent/100, float64(year))))
		out = append(out, g)
	}
	return out
}
