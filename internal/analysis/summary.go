// Package analysis works out what the records of a user say. It only holds pure
// functions; the rules are in docs/02-domain-rules.md.
package analysis

// The roles of a wallet: what its money is for.
const (
	RoleDaily      = "daily"
	RoleBuffer     = "buffer"
	RoleEmergency  = "emergency"
	RoleGoal       = "goal"
	RoleInvestment = "investment"
	RoleDebt       = "debt"
)

// Wallet is what matters here about one end of a transaction.
type Wallet struct {
	Role         string
	CountsAsNeed bool // a debt whose payments are needs
}

// saves tells whether a higher balance of w means that the user saved: it is
// money put aside, or a debt of which less is left.
func (w Wallet) saves() bool {
	switch w.Role {
	case RoleBuffer, RoleEmergency, RoleGoal, RoleInvestment:
		return true
	case RoleDebt:
		return !w.CountsAsNeed
	}
	return false
}

// Transaction is one record of a period.
type Transaction struct {
	Type        string
	Amount, Fee int64
	Bucket      string // of an expense: "needs" or "wants"
	CategoryID  string // "" for a transfer or an adjustment
	Merchant    string
	Salary      bool
	Daily       bool   // food, transport and groceries, which the living cost is for
	Recurring   bool   // made by a recurring transaction
	From, To    Wallet // To is empty unless it is a transfer
}

// Part is an amount and its share of the income.
type Part struct {
	Amount  int64 `json:"amount"`
	Percent *int  `json:"percent"` // null without income
}

// Summary says where the income of a period went. The four parts add up to it.
type Summary struct {
	Income      int64 `json:"income"`
	Needs       Part  `json:"needs"`
	Wants       Part  `json:"wants"`
	Savings     Part  `json:"savings"`
	Unallocated Part  `json:"unallocated"`

	Invested int64 `json:"-"` // moved into investments, less what was moved out; for the 7 Tangga
	Salary   int64 `json:"-"` // the part of the income that is a salary

	// Parts of the needs; see NeedsEstimate.Left.
	Daily     int64 `json:"-"` // food, transport and groceries
	Recurring int64 `json:"-"` // what comes back by itself, with the payments of debts that count as needs
}

// Unrecorded is what the adjustments of a period say was never written down.
// The two do not cancel out: a gain of an investment must not hide spending
// that was forgotten.
type Unrecorded struct {
	Out int64 `json:"out"`
	In  int64 `json:"in"`
}

// Summarize goes through the transactions of one period.
func Summarize(transactions []Transaction) (Summary, Unrecorded) {
	var s Summary
	var u Unrecorded
	save := func(w Wallet, amount int64) {
		if w.saves() {
			s.Savings.Amount += amount
		}
	}
	for _, t := range transactions {
		s.Needs.Amount += t.Fee
		switch t.Type {
		case "income":
			s.Income += t.Amount
			if t.Salary {
				s.Salary += t.Amount
			}
			save(t.From, t.Amount)
		case "expense":
			if t.Bucket == "wants" {
				s.Wants.Amount += t.Amount
			} else {
				s.Needs.Amount += t.Amount
				switch {
				case t.Recurring:
					s.Recurring += t.Amount + t.Fee
				case t.Daily:
					s.Daily += t.Amount + t.Fee
				}
			}
			save(t.From, -t.Amount-t.Fee)
		case "transfer":
			if t.To.CountsAsNeed {
				s.Needs.Amount += t.Amount
				s.Recurring += t.Amount
			}
			save(t.From, -t.Amount-t.Fee)
			save(t.To, t.Amount)
			if t.To.Role == RoleInvestment {
				s.Invested += t.Amount
			}
			if t.From.Role == RoleInvestment {
				s.Invested -= t.Amount
			}
		case "adjustment":
			if t.Amount < 0 {
				u.Out -= t.Amount
			} else {
				u.In += t.Amount
			}
		}
	}
	s.Unallocated.Amount = s.Income - s.Needs.Amount - s.Wants.Amount - s.Savings.Amount
	for _, part := range []*Part{&s.Needs, &s.Wants, &s.Savings, &s.Unallocated} {
		part.Percent = percent(part.Amount, s.Income)
	}
	return s, u
}

// percent rounds half away from zero.
func percent(part, whole int64) *int {
	if whole <= 0 {
		return nil
	}
	half := whole
	if part < 0 {
		half = -whole
	}
	p := int((200*part + half) / (2 * whole))
	return &p
}
