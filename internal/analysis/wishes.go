package analysis

// LongWaitFrom is the price from which a wish waits 30 days instead of 7: 10%
// of the average income. Null while there is no income to compare with.
func LongWaitFrom(closed []Summary) *int64 {
	income := AverageIncome(closed)
	if income == nil {
		return nil
	}
	from := max(1, *income/10)
	return &from
}

// PriceShare is a price in percent of the average income, rounded, and at
// least 1. Null while there is no income to compare with.
func PriceShare(price int64, closed []Summary) *int {
	income := AverageIncome(closed)
	if income == nil {
		return nil
	}
	share := int(max(1, (price*100+*income/2) / *income))
	return &share
}

// AverageIncome is null without a closed period.
func AverageIncome(closed []Summary) *int64 {
	var sum int64
	for _, s := range closed {
		sum += s.Income
	}
	return average(sum, len(closed))
}
