package analysis

// Health holds four indicators. They are never added up to one score, and each
// says on what it is based (docs/02-domain-rules.md).
type Health struct {
	Surplus      Surplus      `json:"surplus"`
	Emergency    Reserve      `json:"emergency"`
	Obligations  Obligations  `json:"obligations"`
	Completeness Completeness `json:"completeness"`
}

// Surplus is what the running period leaves after needs and wants.
type Surplus struct {
	Income  int64 `json:"income"`
	Spent   int64 `json:"spent"`
	Amount  int64 `json:"amount"`
	Percent *int  `json:"percent"` // of the income; null without any
}

// Reserve is how long the emergency fund lasts.
type Reserve struct {
	Saved   int64    `json:"saved"`
	Average *int64   `json:"average"` // needs of a period; null before anything is known
	Months  *float64 `json:"months"`  // one decimal, rounded down
	Periods int      `json:"periods"` // how many the average is of, at most 3
	Source  string   `json:"source"`  // see NeedsEstimate; "" before anything is known
}

// Obligations is what comes back every period whatever happens.
type Obligations struct {
	PerPeriod int64  `json:"per_period"`
	Average   *int64 `json:"average"` // income of a period, see IncomeEstimate; null before anything is known
	Percent   *int   `json:"percent"`
	Periods   int    `json:"periods"` // how many its average is of, at most 3
	Basis     string `json:"basis"`   // "recorded" or "average"
}

// Completeness is how much of the spending was written down.
type Completeness struct {
	Recorded int64 `json:"recorded"`
	Adjusted int64 `json:"adjusted"`
	// ToReconcile counts the wallets that were not compared this period. Until
	// it is 0 there is no percentage: nobody checked yet.
	ToReconcile int  `json:"to_reconcile"`
	Percent     *int `json:"percent"` // rounded down, so 100 means everything
}

// NewHealth works out the indicators from the running period and from what a
// period brings in and needs. periods is how many the average income is of.
func NewHealth(now Summary, missed Unrecorded, toReconcile int, income IncomeEstimate, periods int, needs *NeedsEstimate, saved, obligations int64) Health {
	spent := now.Needs.Amount + now.Wants.Amount
	h := Health{
		Surplus:      Surplus{Income: now.Income, Spent: spent, Amount: now.Income - spent},
		Emergency:    Reserve{Saved: saved},
		Obligations:  Obligations{PerPeriod: obligations, Periods: periods, Basis: income.Basis},
		Completeness: Completeness{Recorded: spent, Adjusted: missed.Out + missed.In, ToReconcile: toReconcile},
	}
	h.Surplus.Percent = percent(h.Surplus.Amount, now.Income)

	if needs != nil && needs.Amount > 0 {
		months := float64(10*saved/needs.Amount) / 10
		h.Emergency.Average, h.Emergency.Months = &needs.Amount, &months
		h.Emergency.Periods, h.Emergency.Source = needs.Periods, needs.Source
	}
	if income.Amount > 0 {
		h.Obligations.Average, h.Obligations.Percent = &income.Amount, percent(obligations, income.Amount)
	}
	if all := spent + h.Completeness.Adjusted; toReconcile == 0 && all > 0 {
		h.Completeness.Percent = Used(spent, all)
	}
	return h
}

// PerPeriod spreads an amount that comes back every so many units over periods
// of a twelfth of a year.
func PerPeriod(amount int64, unit string, every int) int64 {
	days := int64(every)
	switch unit {
	case "month":
		return (2*amount + days) / (2 * days)
	case "week":
		days *= 7
	}
	return (2*365*amount + 12*days) / (2 * 12 * days)
}
