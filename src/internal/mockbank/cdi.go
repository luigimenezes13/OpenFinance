package mockbank

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	weekend   = map[time.Weekday]bool{time.Saturday: true, time.Sunday: true}
	dailyRate = mustPercentage("0.050788")
)

// CDI publishes the same rate, 0.050788% a day, on every weekday, so the API
// measures the return offline with the mock provider. It is not the real CDI.
type CDI struct{}

var _ benchmark.Benchmark = CDI{}

func (CDI) Name() string { return "CDI" }

func (CDI) DailyRates(_ context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	var rates []benchmark.DailyRate
	for day := period.From(); !day.After(period.To()); day = day.AddDays(1) {
		rates = append(rates, publishedOn(day)...)
	}
	return benchmark.NewDailyRates(rates...), nil
}

func publishedOn(day shared.Date) []benchmark.DailyRate {
	if weekend[day.Time().Weekday()] {
		return nil
	}
	return []benchmark.DailyRate{benchmark.NewDailyRate(day, dailyRate)}
}

func mustPercentage(text string) shared.Rate {
	rate, err := shared.ParsePercentage(text)
	if err != nil {
		panic(err)
	}
	return rate
}
