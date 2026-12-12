package allocation

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// TargetAllocation is the share of the portfolio that a risk profile takes as
// reference for each asset class. The shares sum exactly 100%.
type TargetAllocation struct {
	shares map[AssetClass]shared.Rate
}

func (t TargetAllocation) ShareOf(class AssetClass) shared.Rate { return t.shares[class] }

// targetAllocations are the reference allocations of each risk profile, in
// fixed income, funds, variable income and other: 85/10/5/0 conservative,
// 60/20/20/0 moderate and 35/25/40/0 bold. They are a placeholder that waits
// on a product decision, not advice.
var targetAllocations = map[profile.RiskProfile]TargetAllocation{
	profile.Conservative: splitAs(85, 10, 5, 0),
	profile.Moderate:     splitAs(60, 20, 20, 0),
	profile.Bold:         splitAs(35, 25, 40, 0),
}

func TargetAllocationOf(riskProfile profile.RiskProfile) TargetAllocation {
	return targetAllocations[riskProfile]
}

func splitAs(fixedIncome, funds, variableIncome, other int64) TargetAllocation {
	return TargetAllocation{shares: map[AssetClass]shared.Rate{
		FixedIncome:    percent(fixedIncome),
		Funds:          percent(funds),
		VariableIncome: percent(variableIncome),
		Other:          percent(other),
	}}
}

func percent(points int64) shared.Rate {
	share, _ := shared.NewRate(points, 100)
	return share
}
