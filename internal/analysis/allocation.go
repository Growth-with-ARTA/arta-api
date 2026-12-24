package analysis

import (
	"cmp"
	"slices"
)

// Means is what a plan divides, next to the Standing that says in which order.
type Means struct {
	Now            Summary // the running period
	RecurringNeeds int64   // per period, without the payments of debts
	Debts          []Debt  // except the cards that are always paid in full
	Goals          []Goal  // the active ones without the emergency fund, in the order of the user
}

// Debt is one debt and what a recurring transaction pays on it per period.
type Debt struct {
	ID                     string
	Owed, Installment      int64
	CountsAsNeed, Mortgage bool
}

// due is the installment, or less when less is left.
func (d Debt) due() int64 { return min(d.Owed, d.Installment) }

// Goal is what a goal still asks for.
type Goal struct {
	ID        string
	Priority  int
	Left      int64
	PerPeriod *int64 // null without a deadline ahead
}

// Allocation is a suggestion for one whole period. Needs, wants and savings add
// up to the income, unless the needs alone are more than that.
type Allocation struct {
	CurrentStep       int              `json:"current_step"` // of the 7 Tangga; it decides the order of the savings
	Income            IncomeEstimate   `json:"income"`
	Needs             NeedsEstimate    `json:"needs"`
	Wants             WantsShare       `json:"wants"`
	Savings           Part             `json:"savings"`
	NeedsShort        int64            `json:"needs_short"`        // how much the needs are over the income
	InstallmentsShort int64            `json:"installments_short"` // what the savings cannot pay of them
	Rows              []AllocationLine `json:"rows"`
}

// IncomeEstimate is the larger of the two.
type IncomeEstimate struct {
	Amount   int64  `json:"amount"`
	Basis    string `json:"basis"` // "recorded" or "average"
	Recorded int64  `json:"recorded"`
	Average  int64  `json:"average"`
}

// NeedsEstimate is the larger of the two.
type NeedsEstimate struct {
	Part
	Basis     string `json:"basis"` // "average" or "recurring"
	Average   int64  `json:"average"`
	Recurring int64  `json:"recurring"`
}

// WantsShare says what kept the wants from being more: "share" is 30 percent of
// the income, "savings" the 20 percent to save, "installments" the debts.
type WantsShare struct {
	Part
	Basis string `json:"basis"`
}

// AllocationLine is one thing to put money in. The lines from the savings add up
// to them, and so do those from the wants.
type AllocationLine struct {
	From      string  `json:"from"`       // "savings" or "wants"
	Kind      string  `json:"kind"`       // "debt", "buffer", "emergency", "investment", "goal" or "free"
	Reason    string  `json:"reason"`     // see Allocate
	AccountID *string `json:"account_id"` // only of a debt
	GoalID    *string `json:"goal_id"`    // only of a goal
	Amount    int64   `json:"amount"`
	Needed    int64   `json:"needed"` // what the reason asks for; more than Amount when the money ran out
}

// Allocate divides an income by the step of the 7 Tangga the user is on
// (docs/02-domain-rules.md). It is null before a period ended or without any
// income.
func Allocate(s Standing, m Means) *Allocation {
	var needs, income int64
	for _, p := range s.Closed {
		needs += p.Needs.Amount
		income += p.Income
	}
	n := int64(len(s.Closed))
	if n == 0 || max(m.Now.Income, income/n) <= 0 {
		return nil
	}
	a := &Allocation{
		Income: IncomeEstimate{Amount: m.Now.Income, Basis: "recorded", Recorded: m.Now.Income, Average: income / n},
		Needs:  NeedsEstimate{Basis: "average", Average: needs / n, Recurring: m.RecurringNeeds},
		Rows:   []AllocationLine{},
	}
	_, a.CurrentStep = Ladder(s)
	if a.Income.Average > a.Income.Amount {
		a.Income.Amount, a.Income.Basis = a.Income.Average, "average"
	}
	// The debt that is nearly gone comes first, everywhere.
	debts := slices.SortedFunc(slices.Values(m.Debts), func(a, b Debt) int {
		return cmp.Or(cmp.Compare(a.Owed, b.Owed), cmp.Compare(a.ID, b.ID))
	})
	var installments int64
	for _, d := range debts {
		if d.CountsAsNeed {
			a.Needs.Recurring += d.due()
		} else {
			installments += d.due()
		}
	}
	a.Needs.Amount = a.Needs.Average
	if a.Needs.Recurring > a.Needs.Amount {
		a.Needs.Amount, a.Needs.Basis = a.Needs.Recurring, "recurring"
	}

	split := NewSplit(a.Income.Amount)
	fifth, rest := split.Savings.Amount, a.Income.Amount-a.Needs.Amount
	a.Wants = WantsShare{Part{Amount: split.Wants.Amount}, "share"}
	if left := max(0, rest-max(fifth, installments)); left < a.Wants.Amount {
		a.Wants.Amount, a.Wants.Basis = left, "savings"
		if installments > fifth {
			a.Wants.Basis = "installments"
		}
	}
	a.Savings.Amount = max(0, rest-a.Wants.Amount)
	a.NeedsShort = max(0, -rest)
	a.InstallmentsShort = max(0, installments-a.Savings.Amount)
	for _, part := range []*Part{&a.Needs.Part, &a.Wants.Part, &a.Savings} {
		part.Percent = percent(part.Amount, a.Income.Amount)
	}

	a.fromSavings(s, debts, m.Goals, fifth)
	a.fromWants(m.Goals)
	return a
}

// give adds a line for as much as pot still has.
func (a *Allocation) give(pot *int64, line AllocationLine) {
	line.Amount = min(*pot, line.Needed)
	*pot -= line.Amount
	// An installment is due all the same.
	if line.Amount > 0 || line.Reason == "installment" {
		a.Rows = append(a.Rows, line)
	}
}

func (a *Allocation) fromSavings(s Standing, debts []Debt, goals []Goal, fifth int64) {
	pot := a.Savings.Amount
	give := func(kind, reason string, needed int64) {
		a.give(&pot, AllocationLine{From: "savings", Kind: kind, Reason: reason, Needed: needed})
	}
	payOff := func(d Debt, reason string, needed int64) {
		a.give(&pot, AllocationLine{From: "savings", Kind: "debt", Reason: reason, AccountID: &d.ID, Needed: needed})
	}
	for _, d := range debts {
		if !d.CountsAsNeed && d.due() > 0 {
			payOff(d, "installment", d.due())
		}
	}
	switch a.CurrentStep {
	case 1:
		give("buffer", "first_step", firstStep-s.Buffer-s.Emergency)
	case 2:
		for _, d := range debts {
			if !d.Mortgage {
				payOff(d, "smallest_debt", d.Owed-d.due())
			}
		}
	case 3:
		if s.EmergencyTarget != nil {
			give("emergency", "emergency_target", *s.EmergencyTarget-EmergencyFund(s.Emergency, s.Buffer))
		}
	default:
		give("investment", "invest_fifth", fifth)
	}
	for _, g := range goals {
		line := AllocationLine{From: "savings", Kind: "goal", Reason: "goal_target", GoalID: &g.ID, Needed: g.Left}
		if a.CurrentStep > 3 {
			line.Reason, line.Needed = "goal_estimate", 0
			if g.PerPeriod != nil {
				line.Needed = *g.PerPeriod
			}
		}
		if g.Priority < 3 {
			a.give(&pot, line)
		}
	}
	if a.CurrentStep > 3 {
		give("investment", "remainder", pot)
	} else {
		give("free", "remainder", pot)
	}
}

func (a *Allocation) fromWants(goals []Goal) {
	pot := a.Wants.Amount
	for _, g := range goals {
		if g.Priority == 3 && g.PerPeriod != nil {
			a.give(&pot, AllocationLine{From: "wants", Kind: "goal", Reason: "goal_estimate", GoalID: &g.ID, Needed: *g.PerPeriod})
		}
	}
	a.give(&pot, AllocationLine{From: "wants", Kind: "free", Reason: "remainder", Needed: pot})
}

// Invested is what a suggests to invest in a period, 0 on the first steps.
func (a *Allocation) Invested() int64 {
	var sum int64
	for _, r := range a.Rows {
		if r.Kind == "investment" {
			sum += r.Amount
		}
	}
	return sum
}
