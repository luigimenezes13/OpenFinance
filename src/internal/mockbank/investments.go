package mockbank

import (
	"context"
	"strings"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type position struct {
	suffix       string
	name         string
	kind         holding.Kind
	gross        int64
	taxes        int64
	contribution int64
}

var positions = []position{
	{"cdb", "CDB Banco Mock 110% CDI", holding.FixedIncome, 105000, 790, 100000},
	{"fund", "Fundo Mock Renda Fixa", holding.MutualFund, 51600, 220, 50000},
	{"etf", "ETF Mock Ibovespa", holding.ETF, 31475, 0, 30000},
}

const contributionAge = 30 * 24 * time.Hour

// Investments is the same three holdings in Banco Mock for every item, each
// with one contribution 30 days ago and the value of today.
type Investments struct{}

var _ institution.Provider = Investments{}

func (Investments) Name() string { return "mock" }

func (Investments) Institution(context.Context, string) (institution.ReportedInstitution, error) {
	return institution.ReportedInstitution{Name: "Banco Mock"}, nil
}

func (Investments) Holdings(_ context.Context, itemReference string) ([]institution.ReportedHolding, error) {
	now := time.Now().UTC()
	reported := make([]institution.ReportedHolding, len(positions))
	for i, p := range positions {
		reported[i] = institution.ReportedHolding{
			Reference: itemReference + "-" + p.suffix,
			Name:      p.name,
			Kind:      p.kind,
			Currency:  shared.BRL,
			Status:    institution.StillHeld,
			AsOf:      now,
			Gross:     inReais(p.gross),
			Net:       inReais(p.gross - p.taxes),
			Taxes:     inReais(p.taxes),
		}
	}
	return reported, nil
}

func (Investments) Movements(_ context.Context, holdingReference string, since time.Time) ([]institution.ReportedMovement, error) {
	occurredAt := time.Now().UTC().Add(-contributionAge).Truncate(24 * time.Hour)
	for _, p := range positions {
		if strings.HasSuffix(holdingReference, "-"+p.suffix) && !occurredAt.Before(since) {
			return []institution.ReportedMovement{{
				Reference:  holdingReference + "-contribution",
				Kind:       holding.Contribution,
				Amount:     inReais(p.contribution),
				OccurredAt: occurredAt,
			}}, nil
		}
	}
	return nil, nil
}

func inReais(cents int64) shared.Money {
	money, _ := shared.NewMoney(cents, shared.BRL)
	return money
}
