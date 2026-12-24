package analysis

import "testing"

func ptr[T any](v T) *T { return &v }

// said writes met as a word, to compare it.
func said(s Step) string {
	switch {
	case !s.Applicable:
		return "n/a"
	case s.Met == nil:
		return "unknown"
	case *s.Met:
		return "met"
	}
	return "open"
}

func TestLadder(t *testing.T) {
	invests := func(amounts ...int64) (out []Summary) {
		for _, a := range amounts {
			out = append(out, Summary{Income: 1000, Invested: a})
		}
		return out
	}
	// Everything that can be met is.
	done := func(change func(*Standing)) Standing {
		s := Standing{Buffer: 10_000_000, Emergency: 6_000_000, EmergencyTarget: ptr[int64](6_000_000),
			Closed: invests(200, 0, 400), Children: ptr(true), Education: true, Mortgage: ptr[int64](0)}
		if change != nil {
			change(&s)
		}
		return s
	}
	for name, c := range map[string]struct {
		in      Standing
		step    int
		want    string
		current int
	}{
		"all met":                      {done(nil), 7, "open", 7},
		"nothing recorded":             {Standing{}, 1, "open", 1},
		"no debts is met":              {Standing{}, 2, "met", 1},
		"exactly 10 million":           {done(func(s *Standing) { s.Buffer, s.Emergency, s.EmergencyTarget = 4_000_000, 6_000_000, nil }), 1, "met", 3},
		"one rupiah short":             {done(func(s *Standing) { s.Buffer, s.Emergency = 9_999_999, 0 }), 1, "open", 1},
		"a small debt":                 {done(func(s *Standing) { s.Debt = 1 }), 2, "open", 2},
		"no target yet":                {done(func(s *Standing) { s.EmergencyTarget = nil }), 3, "unknown", 3},
		"later steps do not move it":   {done(func(s *Standing) { s.EmergencyTarget = nil }), 4, "met", 3},
		"the first 10 million is kept": {done(func(s *Standing) { s.Buffer = 9_999_999 }), 3, "open", 3},
		"just under a fifth":           {done(func(s *Standing) { s.Closed = invests(200, 0, 399) }), 4, "open", 4},
		"taken out again":              {done(func(s *Standing) { s.Closed = invests(200, 0, -400) }), 4, "open", 4},
		"two periods":                  {done(func(s *Standing) { s.Closed = invests(900, 900) }), 4, "unknown", 4},
		"three without income":         {done(func(s *Standing) { s.Closed = make([]Summary, 3) }), 4, "unknown", 4},
		"no children":                  {done(func(s *Standing) { s.Children, s.Mortgage = ptr(false), ptr[int64](5) }), 5, "n/a", 6},
		"children, nothing saved":      {done(func(s *Standing) { s.Education = false }), 5, "open", 5},
		"family unknown":               {done(func(s *Standing) { s.Children, s.Education = nil, false }), 5, "unknown", 5},
		"family unknown, but saving":   {done(func(s *Standing) { s.Children = nil }), 5, "met", 7},
		"no mortgage":                  {done(func(s *Standing) { s.Mortgage = nil }), 6, "n/a", 7},
		"a mortgage":                   {done(func(s *Standing) { s.Mortgage = ptr[int64](5) }), 6, "open", 6},
	} {
		steps, current := Ladder(c.in)
		if len(steps) != 7 || steps[c.step-1].Number != c.step || said(steps[c.step-1]) != c.want || current != c.current {
			t.Errorf("%s: step %d is %s and the current is %d, want %s and %d",
				name, c.step, said(steps[c.step-1]), current, c.want, c.current)
		}
	}
}

func TestLadderProgress(t *testing.T) {
	steps, _ := Ladder(Standing{Buffer: 2_000_000, Emergency: 12_000_000, Debt: 750_000, EmergencyTarget: ptr[int64](12_000_000),
		Closed: []Summary{{Income: 101, Invested: 19}, {}, {}}})
	for i, want := range []StepProgress{
		{14_000_000, 10_000_000, ptr(140)}, {750_000, 0, nil}, {4_000_000, 12_000_000, ptr(33)}, {19, 21, ptr(90)},
	} {
		got := steps[i].Progress
		if got.Value != want.Value || got.Target != want.Target || (got.Percent == nil) != (want.Percent == nil) ||
			got.Percent != nil && *got.Percent != *want.Percent {
			t.Errorf("step %d: %+v, want %+v", i+1, got, want)
		}
	}
	for _, i := range []int{4, 5, 6} {
		if steps[i].Progress != nil {
			t.Errorf("step %d has an amount: %+v", i+1, steps[i].Progress)
		}
	}
}

func TestInvested(t *testing.T) {
	invest := Wallet{Role: "investment"}
	s, _ := Summarize([]Transaction{
		{Type: "transfer", Amount: 500, Fee: 5, From: daily, To: invest},
		{Type: "transfer", Amount: 100, Fee: 5, From: invest, To: daily},
		{Type: "transfer", Amount: 70, From: invest, To: invest},
		{Type: "income", Amount: 30, From: invest},
		{Type: "adjustment", Amount: 9, From: invest},
	})
	if s.Invested != 400 {
		t.Errorf("invested = %d", s.Invested)
	}
}
