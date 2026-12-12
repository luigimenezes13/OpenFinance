package view

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
)

// Performance has money in cents and rates as decimal text with eight places.
// From and To are the period actually measured.
type Performance struct {
	From            time.Time
	To              time.Time
	TrackedSince    time.Time
	Currency        string
	StartValue      int64
	EndValue        int64
	NetFlows        int64
	Gain            int64
	Return          string
	Benchmark       BenchmarkComparison
	ExcessGain      int64
	ExcessReturn    string
	HoldingsLeftOut int
}

// BenchmarkComparison has a zero RatesUntil when no day of the period had a
// published rate.
type BenchmarkComparison struct {
	Name       string
	Return     string
	Gain       int64
	RatesUntil time.Time
}

func FromReport(report performance.Report, benchmarkName string) Performance {
	return Performance{
		From:            report.Period.From().Time(),
		To:              report.Period.To().Time(),
		TrackedSince:    report.TrackedSince.Time(),
		Currency:        report.StartValue.Currency().Code(),
		StartValue:      report.StartValue.Cents(),
		EndValue:        report.EndValue.Cents(),
		NetFlows:        report.NetFlows.Cents(),
		Gain:            report.Gain.Cents(),
		Return:          report.Return.String(),
		Benchmark:       fromComparison(report.Benchmark, benchmarkName),
		ExcessGain:      report.ExcessGain.Cents(),
		ExcessReturn:    report.ExcessReturn.String(),
		HoldingsLeftOut: report.HoldingsLeftOut,
	}
}

func fromComparison(comparison performance.Comparison, name string) BenchmarkComparison {
	return BenchmarkComparison{
		Name:       name,
		Return:     comparison.Return.String(),
		Gain:       comparison.Gain.Cents(),
		RatesUntil: comparison.RatesUntil.Time(),
	}
}
