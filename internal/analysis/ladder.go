package analysis

// Standing is what the 7 Tangga look at. The criteria are ARTA's own reading
// of them (docs/02-domain-rules.md).
type Standing struct {
	Buffer, Emergency int64
	Debt              int64     // what is owed, except mortgages and cards that are always paid in full
	Mortgage          *int64    // what is owed; null without one
	EmergencyTarget   *int64    // null while it cannot be worked out
	Closed            []Summary // the last periods that ended, at most 3
	Children          *bool     // has or plans to have them; null until answered
	Education         bool      // a goal for them is reached, or was paid into lately
}

// Step is one of the 7 Tangga.
type Step struct {
	Number     int           `json:"number"`
	Applicable bool          `json:"applicable"`
	Met        *bool         `json:"met"`      // null when it does not apply or cannot be judged yet
	Progress   *StepProgress `json:"progress"` // null when there is no amount to compare
}

// StepProgress is in rupiah. For a debt the value is what is left of it, and
// the target 0.
type StepProgress struct {
	Value   int64 `json:"value"`
	Target  int64 `json:"target"`
	Percent *int  `json:"percent"` // rounded down, so 100 means met; null for a debt
}

// Ladder judges the seven steps. The current one is the first that applies and
// is not known to be met; those after it can be met already.
func Ladder(s Standing) (steps []Step, current int) {
	steps = []Step{
		reach(s.Buffer+s.Emergency, firstStep),
		payOff(s.Debt),
		{Applicable: true},
		{Applicable: true},
		{Applicable: true},
		{},
		{Applicable: true, Met: new(bool)}, // giving is never finished
	}
	if s.EmergencyTarget != nil {
		steps[2] = reach(EmergencyFund(s.Emergency, s.Buffer), *s.EmergencyTarget)
	}
	var invested, income int64
	for _, p := range s.Closed {
		invested += p.Invested
		income += p.Income
	}
	if len(s.Closed) == 3 && income > 0 {
		steps[3] = reach(invested, (income+4)/5)
	}
	switch {
	case s.Children != nil && !*s.Children:
		steps[4].Applicable = false
	case s.Children != nil || s.Education:
		steps[4].Met = &s.Education
	}
	if s.Mortgage != nil {
		steps[5] = payOff(*s.Mortgage)
	}
	for i := range steps {
		steps[i].Number = i + 1
		if current == 0 && steps[i].Applicable && (steps[i].Met == nil || !*steps[i].Met) {
			current = i + 1
		}
	}
	return steps, current
}

func reach(value, target int64) Step {
	met := value >= target
	return Step{Applicable: true, Met: &met,
		Progress: &StepProgress{Value: value, Target: target, Percent: NewProgress(value, &target, nil).Percent}}
}

func payOff(left int64) Step {
	met := left == 0
	return Step{Applicable: true, Met: &met, Progress: &StepProgress{Value: left}}
}
