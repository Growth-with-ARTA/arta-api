package analysis

import "testing"

func TestBudgetStatus(t *testing.T) {
	for _, c := range []struct {
		spent, amount int64
		want          string
	}{
		{0, 100, "safe"}, {79, 100, "safe"}, {80, 100, "near"}, {100, 100, "near"}, {101, 100, "over"},
		{799999, 1000000, "safe"}, {999_999_999_999_999, 999_999_999_999_999, "near"},
	} {
		if got := BudgetStatus(c.spent, c.amount); got != c.want {
			t.Errorf("%d of %d = %s, want %s", c.spent, c.amount, got, c.want)
		}
	}
}

func TestEmergencyFund(t *testing.T) {
	for _, c := range []struct{ emergency, buffer, want int64 }{
		{0, 0, 0},
		{9_000_000, 0, 0},                  // all of it for the first step
		{15_000_000, 0, 5_000_000},         // the rest counts
		{15_000_000, 4_000_000, 9_000_000}, // the buffer did part of the first step
		{15_000_000, 12_000_000, 15_000_000},
		{-1, 20_000_000, 0},
	} {
		if got := EmergencyFund(c.emergency, c.buffer); got != c.want {
			t.Errorf("%d and %d = %d, want %d", c.emergency, c.buffer, got, c.want)
		}
	}
	for _, c := range []struct {
		married, children, supports bool
		employment                  string
		want                        int
	}{
		{want: 3}, {married: true, want: 4}, {married: true, children: true, want: 6}, {children: true, want: 6},
		{supports: true, want: 4}, {employment: "employee", want: 3}, {employment: "contract", want: 4},
		{employment: "freelance", want: 6}, {employment: "business", want: 6}, {employment: "student", want: 3},
		{employment: "none", want: 3}, {married: true, employment: "business", want: 6},
		{children: true, employment: "contract", want: 6},
	} {
		if got := EmergencyMultiplier(c.married, c.children, c.supports, c.employment); got != c.want {
			t.Errorf("%+v = %d", c, got)
		}
	}
}

func TestProgress(t *testing.T) {
	target, periods, passed := int64(1000), 3, 0
	p := NewProgress(0, &target, &periods)
	if *p.PerPeriod != 334 || *p.Percent != 0 { // rounded up, so three are enough
		t.Errorf("new = %v %v", *p.PerPeriod, *p.Percent)
	}
	if p = NewProgress(999, &target, &periods); *p.Percent != 99 || *p.PerPeriod != 1 {
		t.Errorf("almost = %v", *p.Percent)
	}
	if p = NewProgress(1200, &target, &periods); *p.Percent != 120 || p.PerPeriod != nil {
		t.Errorf("reached = %v", *p.Percent)
	}
	if p = NewProgress(-50, &target, nil); *p.Percent != 0 || p.PerPeriod != nil {
		t.Errorf("taken out = %v", *p.Percent)
	}
	if NewProgress(0, &target, &passed).PerPeriod != nil || NewProgress(5, nil, &periods).Percent != nil {
		t.Error("an estimate where there is none")
	}
}

func TestUsed(t *testing.T) {
	for _, tt := range []struct {
		spent, amount int64
		want          int
	}{{0, 5, 0}, {1_496_500, 1_500_000, 99}, {1_500_000, 1_500_000, 100}, {120, 100, 120}} {
		if got := *Used(tt.spent, tt.amount); got != tt.want {
			t.Errorf("%d of %d = %d, want %d", tt.spent, tt.amount, got, tt.want)
		}
	}
}
