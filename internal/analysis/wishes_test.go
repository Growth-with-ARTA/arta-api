package analysis

import "testing"

func TestWishes(t *testing.T) {
	if LongWaitFrom(0) != nil || PriceShare(5, 0) != nil {
		t.Fatal("compared with an income that is not there")
	}
	const income = 5_000_000
	if got := *LongWaitFrom(income); got != 500_000 {
		t.Errorf("long wait from %d", got)
	}
	for price, want := range map[int64]int{1: 1, 500_000: 10, 4_000_000: 80, 4_024_999: 80, 4_025_000: 81, 12_500_000: 250} {
		if got := *PriceShare(price, income); got != want {
			t.Errorf("share of %d = %d, want %d", price, got, want)
		}
	}
}
