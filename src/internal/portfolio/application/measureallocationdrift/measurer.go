// Package measureallocationdrift is the use case of comparing the portfolio
// of an investor, by asset class, to the reference allocation of the profile
// of the investor. It only measures: it recommends no asset and places no
// order.
package measureallocationdrift

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/allocation"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Dependencies has Now in any zone: the validity of the profile is checked on
// the day in UTC.
type Dependencies struct {
	Profiles    profile.Repository
	Connections connection.Repository
	Holdings    holding.Repository
	Now         func() time.Time
}

type Measurer struct {
	dependencies Dependencies
}

func New(dependencies Dependencies) *Measurer {
	return &Measurer{dependencies: dependencies}
}

func (m *Measurer) Measure(ctx context.Context, investor shared.InvestorID) (view.AllocationDrift, error) {
	investorProfile, err := m.dependencies.Profiles.ByInvestor(ctx, investor)
	if err != nil {
		return view.AllocationDrift{}, err
	}
	byKind, err := m.portfolioByKind(ctx, investor)
	if err != nil {
		return view.AllocationDrift{}, err
	}
	drift, err := allocation.Measure(investorProfile, shared.DateOf(m.dependencies.Now().UTC()), byKind)
	if err != nil {
		return view.AllocationDrift{}, err
	}
	return view.FromDrift(drift), nil
}

func (m *Measurer) portfolioByKind(ctx context.Context, investor shared.InvestorID) (holding.Subtotals, error) {
	connections, err := m.dependencies.Connections.ByInvestor(ctx, investor)
	if err != nil {
		return holding.Subtotals{}, err
	}
	stored, err := m.dependencies.Holdings.ByInvestor(ctx, investor)
	if err != nil {
		return holding.Subtotals{}, err
	}
	return stored.Active().Consolidate(connections).ByKind(), nil
}
