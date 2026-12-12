package fee

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// calculation is the arithmetic of one semester. Values are net of taxes, as
// the snapshots are, so nothing is assessed before deducting them (art. 28,
// § 1º, IV).
type calculation struct {
	valuedOn        shared.Date
	portfolioValue  shared.Money
	index           shared.Rate
	benchmarkFactor shared.Rate
	excess          shared.Money
	calculated      shared.Money
	markAfter       HighWaterMark
}

// calculate compounds the mark by the share of the benchmark from the day of
// the mark to the end of the semester, takes what the portfolio earned above
// it, and the rate of the schedule over that. The fee is rounded down to the
// cent once, from the exact excess, so any rounding is in favour of the
// investor; the excess shown is rounded down too.
func calculate(mark HighWaterMark, end performance.Point, rates benchmark.DailyRates, schedule Schedule) (calculation, error) {
	factor := rates.ScaledFactor(schedule.benchmarkShare, mark.day, end.Day())
	excess, err := excessOver(mark.index.Multiply(factor), end)
	if err != nil {
		return calculation{}, err
	}
	calculated := excess.Grow(schedule.rate).RoundedDown()
	return calculation{
		valuedOn:        end.Day(),
		portfolioValue:  end.Value(),
		index:           end.Index(),
		benchmarkFactor: factor,
		excess:          excess.RoundedDown(),
		calculated:      calculated,
		markAfter:       mark.after(calculated, end),
	}, nil
}

// excessOver is what the portfolio earned above the updated mark, in money:
// value × (1 − updated mark / index), and zero when the index did not beat
// the mark.
func excessOver(updatedMark shared.Rate, end performance.Point) (shared.ExactMoney, error) {
	if !end.Index().IsGreaterThan(updatedMark) {
		return shared.ZeroMoney(end.Value().Currency()).Exact(), nil
	}
	share, err := end.Index().Subtract(updatedMark).Divide(end.Index())
	if err != nil {
		return shared.ExactMoney{}, err
	}
	return end.Value().Exact().Grow(share), nil
}
