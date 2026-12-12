package fee

import (
	"fmt"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// ChargingPolicy decides how much of a calculated fee is due.
type ChargingPolicy interface {
	Code() string
	Due(calculated shared.Money) shared.Money
}

// ChargingDisabled is the only policy there is. Charging the fee to a retail
// investor depends on a legal opinion and a product decision, so turning it
// on is a change of code: another policy and a billing adapter, neither of
// which exists.
type ChargingDisabled struct{}

func (ChargingDisabled) Code() string { return "disabled" }

// Due is zero, always, whatever was calculated: nothing is ever charged.
func (ChargingDisabled) Due(calculated shared.Money) shared.Money {
	return shared.ZeroMoney(calculated.Currency())
}

var chargingPolicies = map[string]ChargingPolicy{
	ChargingDisabled{}.Code(): ChargingDisabled{},
}

func ChargingPolicyOf(code string) (ChargingPolicy, error) {
	policy, known := chargingPolicies[code]
	if !known {
		return nil, fmt.Errorf("%w: %q", ErrChargingPolicy, code)
	}
	return policy, nil
}
