// Package drift is what the agents read about how far the portfolio of an
// investor is, asset class by asset class, from the reference allocation of
// the risk profile, through the port Reader. It speaks only of asset classes:
// never of a holding, a product or a return to come.
package drift

import (
	"context"
	"errors"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

var (
	ErrNotMeasurable = errors.New("a alocação da carteira não pode ser comparada com o perfil agora")
	ErrShare         = errors.New("fatia da carteira inválida")
	ErrAssetClass    = errors.New("classe de ativo desconhecida")
	ErrRiskProfile   = errors.New("perfil de risco desconhecido")
)

// Reader measures the drift of the portfolio of an investor today. An
// investor without a risk profile, with an expired one, or with an empty
// portfolio is ErrNotMeasurable.
type Reader interface {
	Measure(ctx context.Context, investor user.ID) (Allocation, error)
}

// Allocation is the drift of each asset class from the reference allocation
// of the risk profile it was measured against.
type Allocation struct {
	riskProfile RiskProfile
	classes     Classes
}

func NewAllocation(riskProfile RiskProfile, classes ...ClassDrift) Allocation {
	return Allocation{riskProfile: riskProfile, classes: newClasses(classes)}
}

func (a Allocation) RiskProfile() RiskProfile { return a.riskProfile }

// Beyond are the classes farther than threshold from their reference share,
// above or below it, in the order they were measured.
func (a Allocation) Beyond(threshold Share) Classes {
	return a.classes.filtered(func(c ClassDrift) bool { return c.IsBeyond(threshold) })
}
