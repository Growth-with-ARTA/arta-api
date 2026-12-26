package analysis

import "testing"

func TestWishes(t *testing.T) {
	if LongWaitFrom(nil) != nil || PriceShare(5, nil) != nil || PriceShare(5, []Summary{{}}) != nil {
		t.Fatal("compared with an income that is not there")
	}
	closed := []Summary{{Income: 4_000_000}, {Income: 6_000_000}}
	if got := *LongWaitFrom(closed); got != 500_000 {
		t.Errorf("long wait from %d", got)
	}
	for price, want := range map[int64]int{1: 1, 500_000: 10, 4_000_000: 80, 4_024_999: 80, 4_025_000: 81, 12_500_000: 250} {
		if got := *PriceShare(price, closed); got != want {
			t.Errorf("share of %d = %d, want %d", price, got, want)
		}
	}
}
