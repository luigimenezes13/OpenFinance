// Package portfolio is the anti-corruption layer between the agents and the
// Portfolio context: it reads the performance and the allocation drift
// Portfolio measures and speaks them in the language of the agents. It is
// the only package of the agents that imports Portfolio.
package portfolio

import (
	"context"
	"errors"
	"fmt"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	portfolioperformance "github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Measurer interface {
	Measure(ctx context.Context, investor shared.InvestorID, request measureperformance.Request) (view.Performance, error)
}

// Performance reads the comparison with the benchmark through the use case
// that measures performance for the investor, the same numbers the investor
// sees in the performance report.
type Performance struct {
	measurer Measurer
}

func NewPerformance(measurer Measurer) Performance {
	return Performance{measurer: measurer}
}

func (p Performance) Compare(ctx context.Context, investor user.ID, window performance.Window) (performance.Comparison, error) {
	id, err := shared.NewInvestorID(investor.UUID())
	if err != nil {
		return performance.Comparison{}, err
	}
	measured, err := p.measurer.Measure(ctx, id, measureperformance.Request{
		From: shared.DateOf(window.From().Time()),
		To:   shared.DateOf(window.To().Time()),
	})
	if errors.Is(err, portfolioperformance.ErrNotTracked) {
		return performance.Comparison{}, fmt.Errorf("%w: %w", performance.ErrNotMeasurable, err)
	}
	if err != nil {
		return performance.Comparison{}, err
	}
	return comparisonOf(measured)
}

func comparisonOf(measured view.Performance) (performance.Comparison, error) {
	window, err := performance.NewWindow(performance.DayOf(measured.From), performance.DayOf(measured.To))
	if err != nil {
		return performance.Comparison{}, err
	}
	portfolio, err := performance.ParseReturn(measured.Return)
	if err != nil {
		return performance.Comparison{}, err
	}
	benchmark, err := performance.ParseReturn(measured.Benchmark.Return)
	if err != nil {
		return performance.Comparison{}, err
	}
	publishedUntil := performance.DayOf(measured.Benchmark.RatesUntil)
	return performance.NewComparison(window, portfolio, measured.Benchmark.Name, benchmark, publishedUntil), nil
}
