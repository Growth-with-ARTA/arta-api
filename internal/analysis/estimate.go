package analysis

// IncomeEstimate is what one period brings in. Every screen that plans with an
// income uses this one (docs/02-domain-rules.md).
type IncomeEstimate struct {
	Amount   int64  `json:"amount"`
	Basis    string `json:"basis"` // "recorded" or "average"
	Recorded int64  `json:"recorded"`
	Average  int64  `json:"average"` // 0 before anything is known
	// SalaryArrived makes the recorded income the one to count on, also when an
	// earlier period had more.
	SalaryArrived bool `json:"salary_arrived"`
}

// EstimateIncome takes what was recorded once the salary of the running period
// is there, and until then the larger of that and the average of earlier ones.
func EstimateIncome(now Summary, earlier []int64) IncomeEstimate {
	e := IncomeEstimate{Amount: now.Income, Basis: "recorded", Recorded: now.Income, SalaryArrived: now.Salary > 0}
	if each := Average(earlier); each != nil {
		e.Average = *each
	}
	if !e.SalaryArrived && e.Average > e.Amount {
		e.Amount, e.Basis = e.Average, "average"
	}
	return e
}

// NeedsEstimate is what one period needs: the largest of what is known.
type NeedsEstimate struct {
	Part
	Basis     string `json:"basis"`     // "average" or "recurring", which an older app can read
	Source    string `json:"source"`    // "average", "recurring" or "living_cost"
	Average   int64  `json:"average"`   // 0 without a whole period
	Periods   int    `json:"periods"`   // how many it is the average of, at most 3
	Recurring int64  `json:"recurring"` // with the payments of debts that count as needs
	Living    *int64 `json:"living_cost"`
}

// EstimateNeeds looks at whole, the periods that were recorded from their
// start, at what comes back every period, and at what the user said that living
// costs besides that. It is null while there is neither a whole period nor an
// answer: part of a period would make the needs look small.
func EstimateNeeds(whole []Summary, recurring int64, living *int64) *NeedsEstimate {
	if len(whole) == 0 && living == nil {
		return nil
	}
	e := &NeedsEstimate{Basis: "average", Source: "average", Periods: len(whole), Recurring: recurring, Living: living}
	for _, s := range whole {
		e.Average += s.Needs.Amount
	}
	e.Average /= max(1, int64(len(whole)))
	e.Amount = e.Average
	if recurring > e.Amount {
		e.Amount, e.Basis, e.Source = recurring, "recurring", "recurring"
	}
	if living != nil && *living+recurring > e.Amount {
		e.Amount, e.Basis, e.Source = *living+recurring, "recurring", "living_cost"
	}
	return e
}

// Left is what a period still needs after what now says was recorded: for every
// day, and for what comes back. The living cost that the user filled in is only
// for food, transport and groceries, so a subscription or a gift leaves it
// alone. Any other estimate is of all needs together, and comes back as rest.
func (e NeedsEstimate) Left(now Summary) (daily, rest int64) {
	if e.Source != "living_cost" {
		return 0, max(0, e.Amount-now.Needs.Amount)
	}
	return max(0, *e.Living-now.Daily), max(0, e.Recurring-now.Recurring)
}

// Average is null when there is nothing to divide: an average of nothing says
// nothing.
func Average(amounts []int64) *int64 {
	var sum int64
	for _, amount := range amounts {
		sum += amount
	}
	n := int64(len(amounts))
	if n == 0 || sum < n {
		return nil
	}
	each := sum / n
	return &each
}
