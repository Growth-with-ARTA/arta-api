//go:build integration

package ledger

import (
	"testing"

	"github.com/google/uuid"
)

func TestCompounding(t *testing.T) {
	b := open(setup(t), "budi")
	ask := func(status int, body object) object {
		t.Helper()
		return b.do(status, "POST", "/analysis/compounding", b.token, body)
	}
	want := func(out object, initial, monthly, deposits float64) {
		t.Helper()
		used, years := out["scenario"].(object), rows(out, "rows")
		last := years[len(years)-1].(object)
		if used["initial"] != initial || used["monthly"] != monthly || used["return_percent"] != 5.0 ||
			used["years"] != 10.0 || used["inflation_percent"] != 0.0 || len(years) != 10 || last["deposits"] != deposits {
			t.Fatalf("simulation = %v", out)
		}
	}

	// Without a plan there is nothing to suggest.
	want(ask(200, object{}), 0, 0, 0)

	// The money in the active investment wallets, and not in another.
	for _, changes := range []object{
		{"role": "investment", "opening_balance": 7000000},
		{"role": "investment", "opening_balance": 3000000},
		{"role": "buffer", "opening_balance": 500000},
	} {
		b.do(201, "POST", "/accounts", b.token, with(bank(uuid.NewString()), changes))
	}
	want(ask(200, object{}), 10000000, 0, 10000000)
	want(ask(200, object{"monthly": 1000000}), 10000000, 1000000, 130000000)
	want(ask(200, object{"initial": 0, "monthly": 1000000}), 0, 1000000, 120000000)

	for field, value := range map[string]any{"initial": -1, "monthly": int64(maxAmount), "return_percent": 30.5,
		"years": 0, "inflation_percent": -0.1} {
		out := ask(422, object{field: value})
		if out["error"].(object)["fields"].(object)[field] == nil {
			t.Errorf("%s = %v", field, out)
		}
	}
	ask(422, object{"years": 41})
	// Each is allowed, but together they are more than a number can hold.
	ask(422, object{"initial": int64(maxAmount) - 1, "return_percent": 30, "years": 40})
}
