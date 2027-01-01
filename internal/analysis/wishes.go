package analysis

// LongWaitFrom is the price from which a wish waits 30 days instead of 7: 10%
// of the income of a period. Null while there is no income to compare with.
func LongWaitFrom(income int64) *int64 {
	if income <= 0 {
		return nil
	}
	from := max(1, income/10)
	return &from
}

// PriceShare is a price in percent of the income of a period, rounded, and at
// least 1. Null while there is no income to compare with.
func PriceShare(price, income int64) *int {
	if income <= 0 {
		return nil
	}
	share := int(max(1, (price*100+income/2)/income))
	return &share
}
