package allocation

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Drift is how far the portfolio of an investor is, class by class, from the
// reference allocation of the risk profile. It is a measure, not a
// recommendation: it names no asset and no order.
type Drift struct {
	riskProfile profile.RiskProfile
	total       shared.Money
	classes     []ClassDrift
	leftOut     []shared.Currency
}

// Measure compares the net value of the portfolio by kind of holding to the
// reference allocation of the profile, which must still be valid on day (see
// InvestorProfile.RiskProfileOn). Only amounts in reais are compared, since
// the portfolio does not convert currencies: the others are left out and
// named by LeftOutCurrencies.
func Measure(investor *profile.InvestorProfile, day shared.Date, byKind holding.Subtotals) (Drift, error) {
	riskProfile, err := investor.RiskProfileOn(day)
	if err != nil {
		return Drift{}, err
	}
	values := valuesOf(byKind)
	return Drift{
		riskProfile: riskProfile,
		total:       values.total,
		classes:     values.against(TargetAllocationOf(riskProfile)),
		leftOut:     values.leftOut,
	}, nil
}

func (d Drift) RiskProfile() profile.RiskProfile { return d.riskProfile }

// Total is the net value in reais of the portfolio compared.
func (d Drift) Total() shared.Money { return d.total }

func (d Drift) Each(visit func(ClassDrift)) {
	for _, class := range d.classes {
		visit(class)
	}
}

func (d Drift) LeftOutCurrencies() []shared.Currency { return d.leftOut }

// ClassDrift is the drift of one asset class.
type ClassDrift struct {
	class        AssetClass
	value        shared.Money
	currentShare shared.Rate
	targetShare  shared.Rate
	targetValue  shared.Money
}

func (c ClassDrift) Class() AssetClass { return c.class }

func (c ClassDrift) Value() shared.Money { return c.value }

// CurrentShare is the part of the portfolio in the class, zero when the
// portfolio is empty.
func (c ClassDrift) CurrentShare() shared.Rate { return c.currentShare }

func (c ClassDrift) TargetShare() shared.Rate { return c.targetShare }

// ShareDifference is the current share minus the target share: 0.05 is five
// percentage points above the reference, -0.05 five below.
func (c ClassDrift) ShareDifference() shared.Rate { return c.currentShare.Subtract(c.targetShare) }

// ValueDifference is the value in the class minus what the target share of
// the total would be, that share rounded to the cent, half to the even cent.
func (c ClassDrift) ValueDifference() shared.Money {
	difference, _ := c.value.Subtract(c.targetValue)
	return difference
}
