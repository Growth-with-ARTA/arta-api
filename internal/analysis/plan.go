package analysis

// BudgetStatus compares what was spent with what was meant to be: "safe" below
// 80 percent, "near" up to 100, and "over".
func BudgetStatus(spent, amount int64) string {
	switch {
	case spent > amount:
		return "over"
	case 100*spent >= 80*amount:
		return "near"
	}
	return "safe"
}

// Used is the percentage of a budget that was spent, rounded down: 100 means
// that nothing is left.
func Used(spent, amount int64) *int {
	share := int(100 * spent / amount)
	return &share
}

// firstStep is what the first step of the 7 Tangga keeps for itself.
const firstStep = 10_000_000

// EmergencyFund is what counts as the emergency fund, after the first step took
// what the buffer lacks.
func EmergencyFund(emergency, buffer int64) int64 {
	return max(0, emergency-max(0, firstStep-buffer))
}

// EmergencyMultiplier is how many periods the fund should last when the user
// did not choose a number: more when others depend on them, or when their
// income may stop or go up and down. What the user did not say counts as no.
func EmergencyMultiplier(married, children, supportsOthers bool, employment string) int {
	switch {
	case children, employment == "freelance", employment == "business":
		return 6
	case married, supportsOthers, employment == "contract":
		return 4
	}
	return 3
}

// Progress is how far a goal is.
type Progress struct {
	Saved   int64  `json:"saved"`
	Target  *int64 `json:"target"`  // null while it cannot be worked out
	Percent *int   `json:"percent"` // rounded down, so 100 means that it is there
	// PeriodsLeft counts this period and that of the deadline; 0 when it passed.
	PeriodsLeft *int   `json:"periods_left"`
	PerPeriod   *int64 `json:"per_period"` // an estimate, rounded up
}

// NewProgress works out the shares. periodsLeft is null without a deadline.
func NewProgress(saved int64, target *int64, periodsLeft *int) Progress {
	p := Progress{Saved: saved, Target: target, PeriodsLeft: periodsLeft}
	if target == nil {
		return p
	}
	share := int(max(0, saved) * 100 / *target)
	p.Percent = &share
	if left := *target - saved; left > 0 && periodsLeft != nil && *periodsLeft > 0 {
		n := int64(*periodsLeft)
		each := (left + n - 1) / n
		p.PerPeriod = &each
	}
	return p
}
