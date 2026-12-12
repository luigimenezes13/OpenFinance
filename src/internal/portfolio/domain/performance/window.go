package performance

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// window is the opening point of a period and the points that close each of
// its sub-periods.
type window struct {
	period shared.DateRange
	start  Point
	end    Point
	ends   []Point
}

func (w window) compare(rates benchmark.DailyRates) (Report, error) {
	end := w.end
	benchmarkEnd, err := w.atBenchmark(rates)
	if err != nil {
		return Report{}, err
	}
	netFlows := w.netFlows()
	measuredReturn := w.growth().Subtract(shared.OneRate())
	benchmarkReturn := rates.Factor(w.start.day, end.day).Subtract(shared.OneRate())
	ratesUntil, _ := rates.LastPublished(w.start.day, end.day)
	return Report{
		Period:     w.period,
		StartValue: w.start.Value(),
		EndValue:   end.Value(),
		NetFlows:   shared.BRL.Cents(netFlows),
		Gain:       shared.BRL.Cents(end.value - w.start.value - netFlows),
		Return:     measuredReturn,
		Benchmark: Comparison{
			Return:     benchmarkReturn,
			Gain:       shared.BRL.Cents(benchmarkEnd - w.start.value - netFlows),
			RatesUntil: ratesUntil,
		},
		ExcessGain:   shared.BRL.Cents(end.value - benchmarkEnd),
		ExcessReturn: measuredReturn.Subtract(benchmarkReturn),
	}, nil
}

func (w window) netFlows() int64 {
	var total int64
	for _, p := range w.ends {
		total += p.flow
	}
	return total
}

func (w window) growth() shared.Rate {
	growth := shared.OneRate()
	for _, p := range w.ends {
		growth = growth.Multiply(p.growth)
	}
	return growth
}

// atBenchmark is the value the portfolio would have at the end of the window
// growing at the benchmark, with each flow added at the end of its sub-period.
func (w window) atBenchmark(rates benchmark.DailyRates) (int64, error) {
	simulated := w.start.Value().Exact()
	previous := w.start.day
	for _, p := range w.ends {
		grown, err := simulated.Grow(rates.Factor(previous, p.day)).Plus(p.Flow())
		if err != nil {
			return 0, err
		}
		simulated, previous = grown, p.day
	}
	return simulated.Rounded().Cents(), nil
}
