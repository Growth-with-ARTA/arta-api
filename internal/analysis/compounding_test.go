package analysis

import (
	"math"
	"math/rand/v2"
	"testing"
)

const testLimit = 1_000_000_000_000_000

func TestCompound(t *testing.T) {
	for name, c := range map[string]struct {
		in   Scenario
		last Growth
	}{
		// 10 million at 5% for 10 years, as any calculator with monthly
		// compounding has it.
		"only an initial deposit": {Scenario{Initial: 10_000_000, ReturnPercent: 5, Years: 10},
			Growth{10, 10_000_000, 6_470_095, 16_470_095, 16_470_095}},
		"only monthly deposits": {Scenario{Monthly: 1_000_000, ReturnPercent: 5, Years: 10},
			Growth{10, 120_000_000, 35_282_279, 155_282_279, 155_282_279}},
		"without a return": {Scenario{Initial: 500, Monthly: 100, Years: 2},
			Growth{2, 2900, 0, 2900, 2900}},
		"inflation only": {Scenario{Initial: 1_210_000, Years: 2, InflationPercent: 10},
			Growth{2, 1_210_000, 0, 1_210_000, 1_000_000}},
		"nothing at all": {Scenario{ReturnPercent: 5, Years: 1}, Growth{Year: 1}},
	} {
		rows := Compound(c.in, testLimit)
		if len(rows) != c.in.Years || rows[len(rows)-1] != c.last {
			t.Errorf("%s = %+v, want %+v", name, rows, c.last)
		}
	}
	if rows := Compound(Scenario{Initial: testLimit - 1, ReturnPercent: 30, Years: 40}, testLimit); rows != nil {
		t.Errorf("over the limit = %+v", rows)
	}
}

// Month by month, as a bank would do it.
func TestCompoundAgreesWithEachMonth(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		s := Scenario{
			Initial:       random.Int64N(1_000_000_000),
			Monthly:       random.Int64N(20_000_000),
			ReturnPercent: random.Float64() * 30,
			Years:         1 + random.IntN(40),
		}
		if random.IntN(5) == 0 {
			s.ReturnPercent = 1e-9
		}
		value := float64(s.Initial)
		for _, g := range Compound(s, testLimit) {
			for range 12 {
				value += value*s.ReturnPercent/100/12 + float64(s.Monthly)
			}
			if math.Abs(value-float64(g.Value)) > 1+value*1e-9 {
				t.Fatalf("%+v year %d = %d, month by month %.0f", s, g.Year, g.Value, value)
			}
			if g.Deposits+g.Gain != g.Value || g.Gain < 0 || g.Real != g.Value {
				t.Fatalf("%+v = %+v", s, g)
			}
		}
	}
}
