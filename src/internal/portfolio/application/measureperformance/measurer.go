// Package measureperformance is the use case of measuring the past return of
// the portfolio of an investor against the benchmark.
package measureperformance

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Measurer struct {
	history   holding.History
	benchmark benchmark.Benchmark
	now       func() time.Time
}

func New(history holding.History, benchmark benchmark.Benchmark, now func() time.Time) *Measurer {
	return &Measurer{history: history, benchmark: benchmark, now: now}
}

// Request has a zero From or To for a day the investor did not give. Without
// an end, the period ends today in UTC, the zone of the days of the history.
type Request struct {
	From shared.Date
	To   shared.Date
}

func (m *Measurer) Measure(ctx context.Context, investor shared.InvestorID, request Request) (view.Performance, error) {
	requested, err := performance.Requested(request.From, request.To, shared.DateOf(m.now().UTC()))
	if err != nil {
		return view.Performance{}, err
	}
	series, err := m.track(ctx, investor, shared.Until(requested.To()))
	if err != nil {
		return view.Performance{}, err
	}
	measured, err := series.Measured(requested)
	if err != nil {
		return view.Performance{}, err
	}
	rates, err := m.benchmark.DailyRates(ctx, measured)
	if err != nil {
		return view.Performance{}, err
	}
	report, err := series.Report(requested, rates)
	if err != nil {
		return view.Performance{}, err
	}
	return view.FromReport(report, m.benchmark.Name()), nil
}

func (m *Measurer) track(ctx context.Context, investor shared.InvestorID, recorded shared.DateRange) (performance.Series, error) {
	positions, err := m.history.Positions(ctx, investor, recorded)
	if err != nil {
		return performance.Series{}, err
	}
	movements, err := m.history.Movements(ctx, investor, recorded)
	if err != nil {
		return performance.Series{}, err
	}
	return performance.Track(positions, movements)
}
