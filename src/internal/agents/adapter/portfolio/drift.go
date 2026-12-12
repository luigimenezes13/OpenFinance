package portfolio

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var errEmptyPortfolio = errors.New("a carteira não tem posição em reais")

type DriftMeasurer interface {
	Measure(ctx context.Context, investor shared.InvestorID) (view.AllocationDrift, error)
}

// unmeasurable are the failures of Portfolio that mean the drift cannot be
// measured for the investor now, rather than that Portfolio is down.
var unmeasurable = []error{profile.ErrNotAssessed, profile.ErrExpired}

// AllocationDrift reads the drift by asset class through the use case that
// measures it for the investor, the same numbers GET
// /v1/portfolio/allocation-suggestion serves.
type AllocationDrift struct {
	measurer DriftMeasurer
}

func NewAllocationDrift(measurer DriftMeasurer) AllocationDrift {
	return AllocationDrift{measurer: measurer}
}

func (a AllocationDrift) Measure(ctx context.Context, investor user.ID) (drift.Allocation, error) {
	id, err := shared.NewInvestorID(investor.UUID())
	if err != nil {
		return drift.Allocation{}, err
	}
	measured, err := a.measurer.Measure(ctx, id)
	if isUnmeasurable(err) {
		return drift.Allocation{}, fmt.Errorf("%w: %w", drift.ErrNotMeasurable, err)
	}
	if err != nil {
		return drift.Allocation{}, err
	}
	if measured.Total <= 0 {
		return drift.Allocation{}, fmt.Errorf("%w: %w", drift.ErrNotMeasurable, errEmptyPortfolio)
	}
	return allocationOf(measured)
}

func isUnmeasurable(err error) bool {
	return slices.ContainsFunc(unmeasurable, func(target error) bool { return errors.Is(err, target) })
}

func allocationOf(measured view.AllocationDrift) (drift.Allocation, error) {
	riskProfile, err := drift.ParseRiskProfile(measured.RiskProfile)
	if err != nil {
		return drift.Allocation{}, err
	}
	classes := make([]drift.ClassDrift, 0, len(measured.Classes))
	for _, class := range measured.Classes {
		read, err := classDriftOf(class)
		if err != nil {
			return drift.Allocation{}, err
		}
		classes = append(classes, read)
	}
	return drift.NewAllocation(riskProfile, classes...), nil
}

func classDriftOf(measured view.ClassDrift) (drift.ClassDrift, error) {
	class, classRefused := drift.ParseAssetClass(measured.Class)
	current, currentRefused := drift.ParseShare(measured.CurrentShare)
	target, targetRefused := drift.ParseShare(measured.TargetShare)
	difference, differenceRefused := drift.ParseShare(measured.ShareDifference)
	if err := errors.Join(classRefused, currentRefused, targetRefused, differenceRefused); err != nil {
		return drift.ClassDrift{}, err
	}
	return drift.NewClassDrift(class, current, target, difference), nil
}
