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
	Average *int64   `json:"average"` // needs per period; null before anything is known
	Months  *float64 `json:"months"`  // one decimal, rounded down
	Periods int      `json:"periods"` // how many the average is of, at most 3
}

// Obligations is what comes back every period whatever happens.
type Obligations struct {
	PerPeriod int64  `json:"per_period"`
	Average   *int64 `json:"average"` // income per period; null before anything is known
	Percent   *int   `json:"percent"`
	Periods   int    `json:"periods"`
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

// NewHealth works out the indicators from the running period and from closed,
// the periods before it.
func NewHealth(now Summary, missed Unrecorded, toReconcile int, closed []Summary, saved, obligations int64) Health {
	spent := now.Needs.Amount + now.Wants.Amount
	h := Health{
		Surplus:      Surplus{Income: now.Income, Spent: spent, Amount: now.Income - spent},
		Emergency:    Reserve{Saved: saved, Periods: len(closed)},
		Obligations:  Obligations{PerPeriod: obligations, Periods: len(closed)},
		Completeness: Completeness{Recorded: spent, Adjusted: missed.Out + missed.In, ToReconcile: toReconcile},
	}
	h.Surplus.Percent = percent(h.Surplus.Amount, now.Income)

	var needs, income int64
	for _, s := range closed {
		needs += s.Needs.Amount
		income += s.Income
	}
	if h.Emergency.Average = average(needs, len(closed)); h.Emergency.Average != nil {
		months := float64(10*saved / *h.Emergency.Average) / 10
		h.Emergency.Months = &months
	}
	if h.Obligations.Average = average(income, len(closed)); h.Obligations.Average != nil {
		h.Obligations.Percent = percent(obligations, *h.Obligations.Average)
	}
	if all := spent + h.Completeness.Adjusted; toReconcile == 0 && all > 0 {
		h.Completeness.Percent = Used(spent, all)
	}
	return h
}

// average is null when there is nothing to divide: an average of nothing says
// nothing.
func average(sum int64, n int) *int64 {
	if n == 0 || sum < int64(n) {
		return nil
	}
	each := sum / int64(n)
	return &each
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
