// Package assessperformancefee is the use case of assessing the performance
// fee of every closed semester of an investor not assessed yet. It calculates
// and stores; nothing is charged.
package assessperformancefee

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

// Dependencies has Now in any zone: the days are taken in UTC, the zone of
// the days of the history.
type Dependencies struct {
	History     holding.History
	Benchmark   benchmark.Benchmark
	Assessments fee.Repository
	Schedule    fee.Schedule
	Policy      fee.ChargingPolicy
	UnitOfWork  events.UnitOfWork
	Now         func() time.Time
	NewID       func() uuid.UUID
}

type Assessor struct {
	dependencies Dependencies
}

func New(dependencies Dependencies) *Assessor {
	return &Assessor{dependencies: dependencies}
}

func (a *Assessor) Assess(ctx context.Context, investor shared.InvestorID) (view.FeeAssessments, error) {
	now := a.dependencies.Now()
	series, err := a.track(ctx, investor, shared.Until(shared.DateOf(now.UTC())))
	if err != nil {
		return view.FeeAssessments{}, err
	}
	progress, err := a.progress(ctx, investor, series)
	if err != nil {
		return view.FeeAssessments{}, err
	}
	if err := a.assessPending(ctx, investor, progress, series, now); err != nil {
		return view.FeeAssessments{}, err
	}
	return a.list(ctx, investor)
}

func (a *Assessor) track(ctx context.Context, investor shared.InvestorID, recorded shared.DateRange) (performance.Series, error) {
	positions, err := a.dependencies.History.Positions(ctx, investor, recorded)
	if err != nil {
		return performance.Series{}, err
	}
	movements, err := a.dependencies.History.Movements(ctx, investor, recorded)
	if err != nil {
		return performance.Series{}, err
	}
	return performance.Track(positions, movements)
}

func (a *Assessor) progress(ctx context.Context, investor shared.InvestorID, series performance.Series) (fee.Progress, error) {
	latest, err := a.dependencies.Assessments.Latest(ctx, investor)
	if errors.Is(err, fee.ErrNoAssessment) {
		return fee.FirstProgress(series.TrackedSince()), nil
	}
	if err != nil {
		return fee.Progress{}, err
	}
	return latest.Progress(), nil
}

func (a *Assessor) assessPending(ctx context.Context, investor shared.InvestorID, progress fee.Progress, series performance.Series, now time.Time) error {
	today := shared.DateOf(now.UTC())
	if !progress.IsDueOn(today) {
		return nil
	}
	input, err := a.input(ctx, progress, series, today)
	if err != nil {
		return err
	}
	for progress.IsReadyOn(today, input.Rates) {
		progress, err = a.assessOne(ctx, investor, progress, input, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *Assessor) input(ctx context.Context, progress fee.Progress, series performance.Series, today shared.Date) (fee.Input, error) {
	pending, err := progress.PendingPeriod(today)
	if err != nil {
		return fee.Input{}, err
	}
	rates, err := a.dependencies.Benchmark.DailyRates(ctx, pending)
	if err != nil {
		return fee.Input{}, err
	}
	return fee.Input{Portfolio: series, Benchmark: a.dependencies.Benchmark.Name(), Rates: rates}, nil
}

func (a *Assessor) assessOne(ctx context.Context, investor shared.InvestorID, progress fee.Progress, input fee.Input, now time.Time) (fee.Progress, error) {
	id, err := fee.NewID(a.dependencies.NewID())
	if err != nil {
		return fee.Progress{}, err
	}
	assessment, err := fee.Assess(id, investor, progress, input, a.dependencies.Schedule, a.dependencies.Policy, now)
	if err != nil {
		return fee.Progress{}, err
	}
	err = a.dependencies.UnitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		return a.add(ctx, outbox, assessment)
	})
	if err != nil {
		return fee.Progress{}, err
	}
	return assessment.Progress(), nil
}

func (a *Assessor) add(ctx context.Context, outbox events.Outbox, assessment *fee.Assessment) error {
	if err := a.dependencies.Assessments.Add(ctx, assessment); err != nil {
		return err
	}
	outbox.Record(assessment.RecordedEvents()...)
	return nil
}

func (a *Assessor) list(ctx context.Context, investor shared.InvestorID) (view.FeeAssessments, error) {
	assessments, err := a.dependencies.Assessments.ByInvestor(ctx, investor)
	if err != nil {
		return view.FeeAssessments{}, err
	}
	return view.FromAssessments(assessments, a.dependencies.Policy), nil
}
