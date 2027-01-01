package analysis

import (
	"cmp"
	"slices"
)

// Means is what a plan divides, next to the Standing that says in which order.
type Means struct {
	Now    Summary // the running period
	Income IncomeEstimate
	Needs  *NeedsEstimate
	// Cash is the daily money that is not spoken for: without an income that is
	// for the next period and what is owed on cards that are always paid in full.
	Cash int64
	// Charged corrects the savings of Now for what was bought on debts.
	Charged int64
	Debts   []Debt // except those cards
	Goals   []Goal // the active ones without the emergency fund, in the order of the user
}

// Debt is one debt and what a recurring transaction pays on it per period.
type Debt struct {
	ID                string
	Owed, Installment int64
	// Bill is what was owed on a card, a paylater or an online loan without an
	// installment when the period began. It is due in this period. What was
	// paid or bought since does not change it, so the plan stays the same.
	Bill                   int64
	Paid, Bought           int64 // on it since the period began
	CountsAsNeed, Mortgage bool
}

// Charged is how much of what was bought on d wrongly counts as savings taken
// back. Buying something with a card takes nothing back: it is on the next bill.
// Paying for it at once saves nothing.
func (d Debt) Charged() int64 {
	net := d.Paid - d.Bought
	return max(net, min(d.Paid, max(d.Bill, d.Installment))) - net
}

// due is the bill or the installment, or less when less is left.
func (d Debt) due() int64 {
	if d.Bill > 0 {
		return d.Bill
	}
	return min(d.Owed, d.Installment)
}

// rest is what can be paid off besides what is due. What a card was used for
// since the period began is on the next bill.
func (d Debt) rest() int64 {
	if d.Bill > 0 {
		return 0
	}
	return d.Owed - d.due()
}

// size puts the debts in order.
func (d Debt) size() int64 {
	if d.Bill > 0 {
		return d.Bill
	}
	return d.Owed
}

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
	InstallmentsShort int64            `json:"installments_short"` // what the savings cannot pay of the installments and bills
	Rows              []AllocationLine `json:"rows"`
	Now               Movable          `json:"now"`
}

// Movable says how much of a plan for a whole period can be done today.
type Movable struct {
	Available int64 `json:"available"` // daily money that the needs of this period leave
	Suggested int64 `json:"suggested"` // what is left of the savings, but never more than that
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
	Bill      bool    `json:"bill"`   // a debt that is due in this period; see Debt
	Paid      int64   `json:"paid"`   // what was paid of the bill already; Amount stays the same
}

// Allocate divides an income by the step of the 7 Tangga the user is on
// (docs/02-domain-rules.md). It is null while the needs are not known or without
// any income.
func Allocate(s Standing, m Means) *Allocation {
	if m.Needs == nil || m.Income.Amount <= 0 {
		return nil
	}
	a := &Allocation{Income: m.Income, Needs: *m.Needs, Rows: []AllocationLine{}}
	_, a.CurrentStep = Ladder(s)
	// The debt that is nearly gone comes first, everywhere.
	debts := slices.SortedFunc(slices.Values(m.Debts), func(a, b Debt) int {
		return cmp.Or(cmp.Compare(a.size(), b.size()), cmp.Compare(a.ID, b.ID))
	})
	var installments int64
	for _, d := range debts {
		if !d.CountsAsNeed {
			installments += d.due()
		}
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

	daily, others := a.Needs.Left(m.Now)
	a.Now.Available = max(0, m.Cash-daily-others)
	saved := max(0, m.Now.Savings.Amount+m.Charged)
	a.Now.Suggested = min(a.Now.Available, max(0, a.Savings.Amount-saved))
	return a
}

// give adds a line for as much as pot still has.
func (a *Allocation) give(pot *int64, line AllocationLine) {
	line.Amount = min(*pot, line.Needed)
	*pot -= line.Amount
	// An installment or a bill is due all the same.
	if line.Amount > 0 || line.Reason == "installment" || line.Bill {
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
			if d.Bill > 0 {
				a.give(&pot, AllocationLine{From: "savings", Kind: "debt", Reason: "smallest_debt", AccountID: &d.ID, Needed: d.Bill, Bill: true, Paid: min(d.Paid, d.Bill)})
			} else {
				payOff(d, "installment", d.due())
			}
		}
	}
	switch a.CurrentStep {
	case 1:
		give("buffer", "first_step", FirstStep-s.Buffer-s.Emergency)
	case 2:
		for _, d := range debts {
			if !d.Mortgage {
				payOff(d, "smallest_debt", d.rest())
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
