package analysis

import (
	"slices"
	"testing"
)

func TestReach(t *testing.T) {
	reserve := Aim{Target: 10_000_000, Fixed: true}
	phone := Aim{Target: 4_000_000}
	for name, c := range map[string]struct {
		aims   []Aim
		course Course
		want   []int
	}{
		"steady":                {[]Aim{phone, reserve}, Course{1_000_000, 0, 0}, []int{4, 14}},
		"in the other order":    {[]Aim{reserve, phone}, Course{1_000_000, 0, 0}, []int{10, 14}},
		"a pause first":         {[]Aim{phone}, Course{1_000_000, 6, 0}, []int{10}},
		"the price grows":       {[]Aim{phone}, Course{1_000_000, 0, 10}, []int{5}},
		"a reserve does not":    {[]Aim{reserve}, Course{1_000_000, 0, 10}, []int{10}},
		"what is saved stays":   {[]Aim{{Target: 4_000_000, Saved: 3_000_000}}, Course{1_000_000, 0, 0}, []int{1}},
		"the price runs away":   {[]Aim{{Target: 400_000_000}}, Course{1_000_000, 0, 10}, []int{0}},
		"and holds up the next": {[]Aim{{Target: 400_000_000}, phone}, Course{1_000_000, 0, 10}, []int{0, 0}},
		"nothing to save":       {[]Aim{phone}, Course{}, []int{0}},
	} {
		if got := Reach(c.aims, c.course); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", name, got, c.want)
		}
	}
	base := Course{1_000_000, 0, ExpectedPriceGrowth}
	if h, b := base.Harder(), base.Better(); h != (Course{750_000, 6, 10}) || b != (Course{1_500_000, 0, 3}) {
		t.Errorf("harder %v, better %v", h, b)
	}
}
