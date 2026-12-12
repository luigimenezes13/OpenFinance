package shared

import "math/big"

// ExactMoney is an amount in cents of one currency that may carry a fraction
// of a cent, for the middle of a calculation. It becomes Money only through
// Rounded, so a result is rounded once, at the end.
type ExactMoney struct {
	cents    *big.Rat
	currency Currency
}

func (e ExactMoney) Grow(factor Rate) ExactMoney {
	return ExactMoney{cents: new(big.Rat).Mul(e.value(), factor.value()), currency: e.currency}
}

func (e ExactMoney) Plus(amount Money) (ExactMoney, error) {
	if amount.currency != e.currency {
		return ExactMoney{}, ErrCurrencyMismatch
	}
	return ExactMoney{cents: new(big.Rat).Add(e.value(), amount.Exact().cents), currency: e.currency}, nil
}

// Rounded returns the amount in whole cents, a half cent rounded to the even
// cent.
func (e ExactMoney) Rounded() Money {
	return Money{cents: roundHalfEven(e.value()).Int64(), currency: e.currency}
}

func (e ExactMoney) value() *big.Rat {
	if e.cents == nil {
		return zeroRatio
	}
	return e.cents
}

// RoundedDown returns the amount in whole cents, any fraction of a cent
// dropped toward minus infinity.
func (e ExactMoney) RoundedDown() Money {
	floor := new(big.Int).Div(e.value().Num(), e.value().Denom())
	return Money{cents: floor.Int64(), currency: e.currency}
}
