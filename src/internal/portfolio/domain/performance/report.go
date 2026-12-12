package performance

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Report is the measured past of the portfolio in reais over a period, and the
// same money growing at the benchmark instead.
type Report struct {
	Period          shared.DateRange
	TrackedSince    shared.Date
	StartValue      shared.Money
	EndValue        shared.Money
	NetFlows        shared.Money
	Gain            shared.Money
	Return          shared.Rate
	Benchmark       Comparison
	ExcessGain      shared.Money
	ExcessReturn    shared.Rate
	HoldingsLeftOut int
}

// Comparison is the portfolio as if it had grown at the benchmark, with the
// same flows on the same days. RatesUntil is the last day with a published
// rate in the period, and is zero when no day of the period was published.
type Comparison struct {
	Return     shared.Rate
	Gain       shared.Money
	RatesUntil shared.Date
}

// Report measures the period that requested covers (see Measured). The
// benchmark compounds only the rates published in it. Money is exact until the
// end: the benchmark value is rounded half to even to the cent once, and every
// amount of money in the report is derived from it in whole cents, so Gain
// minus the benchmark Gain is ExcessGain.
func (s Series) Report(requested shared.DateRange, rates benchmark.DailyRates) (Report, error) {
	w, err := s.window(requested)
	if err != nil {
		return Report{}, err
	}
	report, err := w.compare(rates)
	if err != nil {
		return Report{}, err
	}
	report.TrackedSince = s.TrackedSince()
	report.HoldingsLeftOut = s.holdingsLeftOut
	return report, nil
}
