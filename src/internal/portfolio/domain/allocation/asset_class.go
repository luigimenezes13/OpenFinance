// Package allocation compares the portfolio of an investor, by asset class,
// to the reference allocation of the risk profile of the investor. It speaks
// only of asset classes: never of a specific asset, never of a return to
// come, and it places no order.
package allocation

import (
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
)

// AssetClass is a broad group of holdings that the allocation is compared
// by. It is coarser than the kind of a holding.
type AssetClass struct {
	code string
}

var (
	FixedIncome    = AssetClass{"fixed_income"}
	Funds          = AssetClass{"funds"}
	VariableIncome = AssetClass{"variable_income"}
	Other          = AssetClass{"other"}
)

var assetClasses = []AssetClass{FixedIncome, Funds, VariableIncome, Other}

// AssetClasses are every asset class, in the order the drift lists them.
func AssetClasses() []AssetClass { return slices.Clone(assetClasses) }

func (c AssetClass) Code() string { return c.code }

func (c AssetClass) String() string { return c.code }

// classOfKind groups the kinds of holding. A pension plan is fixed income and
// a structured note is a fund, as their risk is closer to those classes than
// to variable income.
var classOfKind = map[holding.Kind]AssetClass{
	holding.FixedIncome:    FixedIncome,
	holding.Pension:        FixedIncome,
	holding.MutualFund:     Funds,
	holding.StructuredNote: Funds,
	holding.Equity:         VariableIncome,
	holding.ETF:            VariableIncome,
	holding.OtherKind:      Other,
}

// ClassOf is the asset class of a kind, and Other for a kind it does not
// know, so no value is ever left out of the comparison.
func ClassOf(kind holding.Kind) AssetClass {
	class, known := classOfKind[kind]
	if !known {
		return Other
	}
	return class
}
