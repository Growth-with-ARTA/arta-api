package analysis

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// lines writes the rows as "kind reason amount/needed", the wants after "|".
func lines(a *Allocation) string {
	var savings, wants []string
	for _, r := range a.Rows {
		text := fmt.Sprintf("%s %s %d/%d", r.Kind, r.Reason, r.Amount, r.Needed)
		if r.AccountID != nil {
			text = *r.AccountID + " " + text
		}
		if r.GoalID != nil {
			text = *r.GoalID + " " + text
		}
		if r.From == "wants" {
			wants = append(wants, text)
		} else {
			savings = append(savings, text)
		}
	}
	return strings.Join(savings, ", ") + " | " + strings.Join(wants, ", ")
}

// past is one closed period.
func past(income, needs int64) []Summary {
	return []Summary{{Income: income, Needs: Part{Amount: needs}}}
}

// given is what a case starts from; recurring is without the debts that are needs.
type given struct {
	Means
	recurring int64
}

// from fills in the estimates the way package ledger does, out of closed, which
// were all recorded from their start.
func (g given) from(closed []Summary) Means {
	m := g.Means
	var incomes []int64
	for _, s := range closed {
		incomes = append(incomes, s.Income)
	}
	for _, d := range m.Debts {
		if d.CountsAsNeed {
			g.recurring += d.due()
		}
	}
	m.Income, m.Needs = EstimateIncome(m.Now, incomes), EstimateNeeds(closed, g.recurring, nil)
	return m
}

func TestAllocateShares(t *testing.T) {
	loan := func(installment int64, need bool) []Debt {
		return []Debt{{ID: "loan", Owed: 100_000, Installment: installment, CountsAsNeed: need}}
	}
	for name, c := range map[string]struct {
		closed                 []Summary
		means                  given
		income                 string
		needs                  string
		wants                  string
		savings                int64
		needsShort, debtsShort int64
	}{
		"the average of the income":  {past(1000, 400), given{}, "1000 average", "400 average", "300 share", 300, 0, 0},
		"a better period":            {past(1000, 400), given{Means: Means{Now: Summary{Income: 2000}}}, "2000 recorded", "400 average", "600 share", 1000, 0, 0},
		"a period without needs":     {past(1000, 0), given{}, "1000 average", "0 average", "300 share", 700, 0, 0},
		"recurring needs":            {past(1000, 400), given{recurring: 600}, "1000 average", "600 recurring", "200 savings", 200, 0, 0},
		"a debt that is a need":      {past(1000, 400), given{Means{Debts: loan(200, true)}, 300}, "1000 average", "500 recurring", "300 share", 200, 0, 0},
		"a fifth is kept":            {past(1000, 700), given{}, "1000 average", "700 average", "100 savings", 200, 0, 0},
		"installments over a fifth":  {past(1000, 400), given{Means: Means{Debts: loan(500, false)}}, "1000 average", "400 average", "100 installments", 500, 0, 0},
		"installments too high":      {past(1000, 400), given{Means: Means{Debts: loan(700, false)}}, "1000 average", "400 average", "0 installments", 600, 0, 100},
		"needs are all of it":        {past(1000, 1000), given{}, "1000 average", "1000 average", "0 savings", 0, 0, 0},
		"needs over the income":      {past(1000, 1200), given{Means: Means{Debts: loan(50, false)}}, "1000 average", "1200 average", "0 savings", 0, 200, 50},
		"no more than what is owed":  {past(1_000_000, 0), given{Means: Means{Debts: loan(900_000, false)}}, "1000000 average", "0 average", "300000 share", 700_000, 0, 0},
		"income only in this period": {past(0, 400), given{Means: Means{Now: Summary{Income: 1000}}}, "1000 recorded", "400 average", "300 share", 300, 0, 0},
	} {
		a := Allocate(Standing{Closed: c.closed}, c.means.from(c.closed))
		got := []string{fmt.Sprint(a.Income.Amount, " ", a.Income.Basis), fmt.Sprint(a.Needs.Amount, " ", a.Needs.Basis), fmt.Sprint(a.Wants.Amount, " ", a.Wants.Basis)}
		if got[0] != c.income || got[1] != c.needs || got[2] != c.wants || a.Savings.Amount != c.savings {
			t.Errorf("%s: %v, savings %d", name, got, a.Savings.Amount)
		}
		if a.NeedsShort != c.needsShort || a.InstallmentsShort != c.debtsShort {
			t.Errorf("%s: short %d and %d", name, a.NeedsShort, a.InstallmentsShort)
		}
	}

	first := Means{Now: Summary{Income: 1000, Salary: 1000}}
	if Allocate(Standing{}, given{Means: first}.from(nil)) != nil {
		t.Error("a plan without knowing what living costs")
	}
	first.Income, first.Needs = EstimateIncome(first.Now, nil), EstimateNeeds(nil, 100, ptr[int64](500))
	if a := Allocate(Standing{}, first); a == nil || a.Needs.Amount != 600 || a.Needs.Source != "living_cost" || a.Savings.Amount != 200 {
		t.Errorf("the first period with a living cost = %+v", a)
	}
	if Allocate(Standing{Closed: past(0, 400)}, given{}.from(past(0, 400))) != nil {
		t.Error("a plan without income")
	}
}

func TestAllocateRows(t *testing.T) {
	// 10 million, of which 4 are needs: 3 for wants and 3 to save.
	closed := past(10_000_000, 4_000_000)
	invested := []Summary{closed[0], closed[0], closed[0]}
	safe := Standing{Closed: closed, Buffer: 10_000_000}
	fund := safe
	fund.EmergencyTarget = ptr[int64](12_000_000)
	fourth := fund
	fourth.Emergency, fourth.Closed = 12_000_000, invested
	goals := []Goal{
		{ID: "safety", Priority: 1, Left: 500_000, PerPeriod: ptr[int64](100_000)},
		{ID: "laptop", Priority: 2, Left: 900_000, PerPeriod: ptr[int64](300_000)},
		{ID: "someday", Priority: 2, Left: 700_000},
		{ID: "holiday", Priority: 3, Left: 4_000_000, PerPeriod: ptr[int64](400_000)},
		{ID: "dream", Priority: 3, Left: 4_000_000},
	}
	with := func(s Standing, change func(*Standing)) Standing { change(&s); return s }
	const rest = " | free remainder 3000000/3000000"
	for name, c := range map[string]struct {
		at    Standing
		debts []Debt
		goals []Goal
		step  int
		want  string
	}{
		"1: the fund counts for the first step": {with(safe, func(s *Standing) { s.Buffer, s.Emergency = 6_000_000, 2_000_000 }), nil, goals[:1], 1,
			"buffer first_step 2000000/2000000, safety goal goal_target 500000/500000, free remainder 500000/500000" + rest},
		"1: not enough": {Standing{Closed: closed}, nil, goals[:2], 1,
			"buffer first_step 3000000/10000000" + rest},
		"2: the smallest first, less its installment": {with(safe, func(s *Standing) { s.Debt = 1 }), []Debt{
			{ID: "big", Owed: 9_000_000, Installment: 500_000},
			{ID: "home", Owed: 90_000, Mortgage: true},
			{ID: "motor", Owed: 1_600_000, Installment: 800_000, CountsAsNeed: true},
			{ID: "small", Owed: 200_000, Installment: 300_000},
		}, goals, 2,
			"small debt installment 200000/200000, big debt installment 500000/500000, motor debt smallest_debt 800000/800000, " +
				"big debt smallest_debt 1500000/8500000 | holiday goal goal_estimate 400000/400000, free remainder 2600000/2600000"},
		"3: the fund, then the goals in order": {with(fund, func(s *Standing) { s.Emergency = 10_500_000 }), nil, goals, 3,
			"emergency emergency_target 1500000/1500000, safety goal goal_target 500000/500000, laptop goal goal_target 900000/900000, " +
				"someday goal goal_target 100000/700000 | holiday goal goal_estimate 400000/400000, free remainder 2600000/2600000"},
		"3: without a target": {safe, nil, nil, 3, "free remainder 3000000/3000000" + rest},
		"4: a fifth, the estimates, and the rest": {fourth, nil, goals, 4,
			"investment invest_fifth 2000000/2000000, safety goal goal_estimate 100000/100000, laptop goal goal_estimate 300000/300000, " +
				"investment remainder 600000/600000 | holiday goal goal_estimate 400000/400000, free remainder 2600000/2600000"},
		"a mortgage that is no need comes first too": {with(fourth, func(s *Standing) { s.Mortgage = ptr[int64](50_000_000) }),
			[]Debt{{ID: "home", Owed: 50_000_000, Installment: 2_500_000, Mortgage: true}}, nil, 4,
			"home debt installment 2500000/2500000, investment invest_fifth 500000/2000000" + rest},
	} {
		a := Allocate(c.at, given{Means: Means{Debts: c.debts, Goals: c.goals}}.from(c.at.Closed[:1]))
		if got := lines(a); a.CurrentStep != c.step || got != c.want {
			t.Errorf("%s: step %d\n got %s\nwant %s", name, a.CurrentStep, got, c.want)
		}
		if got := a.Invested(); strings.HasPrefix(name, "4:") && got != 2_600_000 || c.step < 4 && got != 0 {
			t.Errorf("%s: invested %d", name, got)
		}
	}

	// An installment is named even when there is nothing to pay it from.
	a := Allocate(Standing{}, given{Means: Means{Debts: []Debt{{ID: "loan", Owed: 900, Installment: 100}}}}.from(past(1000, 1000)))
	if got := lines(a); got != "loan debt installment 0/100 | " {
		t.Errorf("no money: %s", got)
	}
}

func TestAllocateAddsUp(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 3))
	some := func(most int64) int64 { return max(0, r.Int64N(most+most/3)-most/3) }
	for i := range 2000 {
		s := Standing{Buffer: some(20_000_000), Emergency: some(20_000_000), Closed: past(1+some(9_000_000), some(9_000_000))}
		if r.IntN(2) == 0 {
			s.EmergencyTarget = ptr(1 + some(20_000_000))
		}
		if r.IntN(2) == 0 {
			s.Closed = append(s.Closed, s.Closed[0], Summary{Income: 7, Invested: some(9_000_000)})
		}
		m := Means{Cash: some(9_000_000) - 1_000_000, Now: Summary{Income: some(9_000_000), Needs: Part{Amount: some(3_000_000)},
			Savings: Part{Amount: some(3_000_000) - 500_000}}}
		left := map[string]int64{}
		for id := range r.IntN(4) {
			d := Debt{ID: fmt.Sprint("d", id), Owed: some(5_000_000), Installment: some(2_000_000), CountsAsNeed: r.IntN(2) == 0, Mortgage: r.IntN(3) == 0}
			if !d.CountsAsNeed && d.Installment == 0 {
				d.Bill = some(3_000_000)
			}
			left[d.ID] = max(d.Owed, d.Bill)
			if d.CountsAsNeed {
				left[d.ID] -= d.due()
			}
			if !d.Mortgage {
				s.Debt += d.Owed
			}
			m.Debts = append(m.Debts, d)
		}
		for id := range r.IntN(5) {
			g := Goal{ID: fmt.Sprint("g", id), Priority: 1 + r.IntN(3), Left: 1 + some(5_000_000)}
			if r.IntN(2) == 0 {
				g.PerPeriod = ptr(1 + some(g.Left))
			}
			m.Goals = append(m.Goals, g)
		}

		a := Allocate(s, given{m, some(3_000_000)}.from(s.Closed))
		if a.Now.Suggested < 0 || a.Now.Suggested > max(0, m.Cash) || a.Now.Suggested > a.Savings.Amount || a.Now.Available > max(0, m.Cash) {
			t.Fatalf("%d: move %+v of %d", i, a.Now, m.Cash)
		}
		if a.Needs.Amount+a.Wants.Amount+a.Savings.Amount != a.Income.Amount+a.NeedsShort {
			t.Fatalf("%d: the parts of %+v do not add up", i, a)
		}
		sums := map[string]int64{}
		for _, row := range a.Rows {
			if row.Amount < 0 || row.Amount > row.Needed {
				t.Fatalf("%d: %+v", i, row)
			}
			sums[row.From] += row.Amount
			if row.AccountID != nil {
				if left[*row.AccountID] -= row.Amount; left[*row.AccountID] < 0 {
					t.Fatalf("%d: more than is owed: %+v", i, a.Rows)
				}
			}
		}
		if sums["savings"] != a.Savings.Amount || sums["wants"] != a.Wants.Amount {
			t.Fatalf("%d: rows %v of %+v", i, sums, a)
		}
	}
}

func TestAllocateBill(t *testing.T) {
	// 10 million, of which 4 are needs: 3 for wants and 3 to save.
	closed := past(10_000_000, 4_000_000)
	plan := func(owed int64, now Summary, paid, bought int64) *Allocation {
		d := Debt{ID: "later", Owed: owed, Bill: 700_000, Paid: paid, Bought: bought}
		m := Means{Now: now, Cash: 9_000_000, Charged: d.Charged(), Debts: []Debt{d}}
		return Allocate(Standing{Debt: owed, Closed: closed}, given{Means: m}.from(closed))
	}
	const want = "later debt smallest_debt 700000/700000, buffer first_step 2300000/10000000 | free remainder 3000000/3000000"
	for name, c := range map[string]struct {
		a         *Allocation
		suggested int64
	}{
		"the bill comes before the reserve": {plan(700_000, Summary{}, 0, 0), 3_000_000},
		"paying it changes nothing":         {plan(0, Summary{Savings: Part{Amount: 700_000}}, 700_000, 0), 2_300_000},
		"buying is for the next bill":       {plan(800_000, Summary{Savings: Part{Amount: -100_000}}, 0, 100_000), 3_000_000},
		"paying it and buying again":        {plan(100_000, Summary{Savings: Part{Amount: 600_000}}, 700_000, 100_000), 2_300_000},
	} {
		if got := lines(c.a); got != want || !c.a.Rows[0].Bill || c.a.Now.Suggested != c.suggested {
			t.Errorf("%s: move %d\n got %s\nwant %s", name, c.a.Now.Suggested, got, want)
		}
	}
	// Bought and paid at once, without a bill: nothing was saved.
	if got := (Debt{Paid: 500, Bought: 500}).Charged(); got != 0 {
		t.Errorf("charged %d", got)
	}
	// An installment was paid and something was bought after it.
	if got := (Debt{Installment: 300, Paid: 300, Bought: 100}).Charged(); got != 100 {
		t.Errorf("charged %d next to an installment", got)
	}
}

func TestEstimates(t *testing.T) {
	for name, c := range map[string]struct {
		now     Summary
		earlier []int64
		want    IncomeEstimate
	}{
		"the salary is less than before": {Summary{Income: 3_000_000, Salary: 3_000_000}, []int64{4_000_000}, IncomeEstimate{3_000_000, "recorded", 3_000_000, 4_000_000, true}},
		"only a gift":                    {Summary{Income: 200_000}, []int64{4_000_000}, IncomeEstimate{4_000_000, "average", 200_000, 4_000_000, false}},
		"nothing is known":               {Summary{}, nil, IncomeEstimate{Basis: "recorded"}},
	} {
		if got := EstimateIncome(c.now, c.earlier); got != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	whole := []Summary{{Needs: Part{Amount: 900}}, {Needs: Part{Amount: 700}}}
	for name, c := range map[string]struct {
		whole     []Summary
		recurring int64
		living    *int64
		amount    int64
		source    string
	}{
		"the average":      {whole, 100, ptr[int64](600), 800, "average"},
		"what comes back":  {whole, 1000, nil, 1000, "recurring"},
		"the living costs": {whole, 300, ptr[int64](600), 900, "living_cost"},
	} {
		if got := EstimateNeeds(c.whole, c.recurring, c.living); got.Amount != c.amount || got.Source != c.source {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if EstimateNeeds(nil, 500, nil) != nil {
		t.Error("needs out of nothing but the bills")
	}
}
