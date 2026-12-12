package allocation

import (
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// classValues are the net values in reais of the portfolio by asset class.
type classValues struct {
	byClass map[AssetClass]shared.Money
	total   shared.Money
	leftOut []shared.Currency
}

func valuesOf(byKind holding.Subtotals) classValues {
	values := classValues{byClass: map[AssetClass]shared.Money{}, total: shared.ZeroMoney(shared.BRL)}
	byKind.Each(values.include)
	return values
}

func (v *classValues) include(subtotal holding.Subtotal) {
	net := subtotal.Net()
	if !net.IsIn(shared.BRL) {
		v.leaveOut(net.Currency())
		return
	}
	kind, _ := holding.ParseKind(subtotal.Label())
	class := ClassOf(kind)
	v.byClass[class] = inReais(v.valueOf(class), net)
	v.total = inReais(v.total, net)
}

// inReais adds two amounts that include has already found in reais.
func inReais(amount, more shared.Money) shared.Money {
	sum, _ := amount.Add(more)
	return sum
}

func (v *classValues) leaveOut(currency shared.Currency) {
	if slices.Contains(v.leftOut, currency) {
		return
	}
	v.leftOut = append(v.leftOut, currency)
}

func (v classValues) valueOf(class AssetClass) shared.Money {
	value, kept := v.byClass[class]
	if !kept {
		return shared.ZeroMoney(shared.BRL)
	}
	return value
}

func (v classValues) against(target TargetAllocation) []ClassDrift {
	drifts := make([]ClassDrift, 0, len(assetClasses))
	for _, class := range assetClasses {
		drifts = append(drifts, v.driftOf(class, target.ShareOf(class)))
	}
	return drifts
}

func (v classValues) driftOf(class AssetClass, targetShare shared.Rate) ClassDrift {
	value := v.valueOf(class)
	return ClassDrift{
		class:        class,
		value:        value,
		currentShare: v.shareOf(value),
		targetShare:  targetShare,
		targetValue:  v.total.Exact().Grow(targetShare).Rounded(),
	}
}

func (v classValues) shareOf(value shared.Money) shared.Rate {
	if v.total.IsZero() {
		return shared.ZeroRate()
	}
	share, _ := shared.NewRate(value.Cents(), v.total.Cents())
	return share
}
