package analysis

import "testing"

func TestHealth(t *testing.T) {
	income := IncomeEstimate{Amount: 4000000, Basis: "average"}
	needs := &NeedsEstimate{Part: Part{Amount: 1500000}, Source: "average", Periods: 2}
	now := Summary{Income: 4000000, Needs: Part{Amount: 900000}, Wants: Part{Amount: 100000}}
	h := NewHealth(now, Unrecorded{Out: 20000, In: 5000}, 0, income, 2, needs, 4199999, 1000000)
	if s := h.Surplus; s.Amount != 3000000 || *s.Percent != 75 {
		t.Errorf("surplus = %+v", s)
	}
	if e := h.Emergency; *e.Average != 1500000 || *e.Months != 2.7 || e.Periods != 2 {
		t.Errorf("emergency = %v months of %d", *e.Months, *e.Average)
	}
	if o := h.Obligations; *o.Average != 4000000 || *o.Percent != 25 {
		t.Errorf("obligations = %d%% of %d", *o.Percent, *o.Average)
	}
	// 1,000,000 of 1,025,000 is 97.56 percent.
	if c := h.Completeness; c.Recorded != 1000000 || c.Adjusted != 25000 || *c.Percent != 97 {
		t.Errorf("completeness = %d%% of %+v", *c.Percent, c)
	}

	if c := NewHealth(now, Unrecorded{}, 1, income, 2, needs, 0, 0).Completeness; c.Percent != nil {
		t.Errorf("complete while a wallet was never compared: %d%%", *c.Percent)
	}
	empty := NewHealth(Summary{}, Unrecorded{}, 0, IncomeEstimate{}, 0, nil, 0, 0)
	if empty.Surplus.Percent != nil || empty.Emergency.Months != nil || empty.Obligations.Percent != nil || empty.Completeness.Percent != nil {
		t.Errorf("numbers out of nothing: %+v", empty)
	}
	if over := NewHealth(Summary{Income: 100, Needs: Part{Amount: 150}}, Unrecorded{}, 0, IncomeEstimate{}, 0, nil, 0, 0).Surplus; over.Amount != -50 || *over.Percent != -50 {
		t.Errorf("overspent = %+v", over)
	}
}

func TestPerPeriod(t *testing.T) {
	for _, c := range []struct {
		unit  string
		every int
		want  int64
	}{
		{"month", 1, 120000}, {"month", 12, 10000}, {"month", 7, 17143},
		{"week", 1, 521429}, {"week", 2, 260714}, {"day", 1, 3650000}, {"day", 30, 121667},
	} {
		if got := PerPeriod(120000, c.unit, c.every); got != c.want {
			t.Errorf("every %d %s = %d, want %d", c.every, c.unit, got, c.want)
		}
	}
}
