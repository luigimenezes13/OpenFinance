package persistence

import "github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"

// coverage is the first and the last stored day of a benchmark. Every day
// between them was already asked for, published or not, because a missing
// span always reaches the stored days: no hole is left between them.
type coverage struct {
	first shared.Date
	last  shared.Date
	known bool
}

func (c coverage) missingFrom(period shared.DateRange) []shared.DateRange {
	if !c.known {
		return []shared.DateRange{period}
	}
	before := span(period.From(), c.first.AddDays(-1))
	after := span(c.last.AddDays(1), period.To())
	return append(before, after...)
}

func span(from, to shared.Date) []shared.DateRange {
	period, err := shared.NewDateRange(from, to)
	if err != nil {
		return nil
	}
	return []shared.DateRange{period}
}
