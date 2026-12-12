// Package consolidateportfolio is the use case of reading the consolidated
// portfolio of an investor.
package consolidateportfolio

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Consolidator struct {
	connections connection.Repository
	holdings    holding.Repository
}

func New(connections connection.Repository, holdings holding.Repository) *Consolidator {
	return &Consolidator{connections: connections, holdings: holdings}
}

// Portfolio is the holdings the investor still has, with the totals.
type Portfolio struct {
	Holdings      []view.Holding
	ByInstitution []view.Subtotal
	ByKind        []view.Subtotal
	ByCurrency    []view.Subtotal
}

func (c *Consolidator) Consolidate(ctx context.Context, investor shared.InvestorID) (Portfolio, error) {
	connections, err := c.connections.ByInvestor(ctx, investor)
	if err != nil {
		return Portfolio{}, err
	}
	stored, err := c.holdings.ByInvestor(ctx, investor)
	if err != nil {
		return Portfolio{}, err
	}
	active := stored.Active()
	consolidation := active.Consolidate(connections)
	return Portfolio{
		Holdings:      listed(active, connections),
		ByInstitution: view.FromSubtotals(consolidation.ByInstitution()),
		ByKind:        view.FromSubtotals(consolidation.ByKind()),
		ByCurrency:    view.FromSubtotals(consolidation.ByCurrency()),
	}, nil
}

func listed(holdings holding.Holdings, directory holding.InstitutionDirectory) []view.Holding {
	out := []view.Holding{}
	holdings.Each(func(h *holding.Holding) { out = append(out, view.FromHolding(h, directory)) })
	return out
}
