package shared

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

var ErrRate = errors.New("taxa inválida")

var decimalText = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

const ratePlaces = 8

var (
	zeroRatio  = new(big.Rat)
	oneRatio   = big.NewRat(1, 1)
	onePercent = big.NewRat(1, 100)
	rateScale  = new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(ratePlaces), nil))
)

// Rate is an exact ratio, such as a return or a daily interest rate: 0.01 is
// 1%. Every operation returns a new Rate, and the zero value is zero.
type Rate struct {
	ratio *big.Rat
}

func ZeroRate() Rate { return Rate{ratio: zeroRatio} }

func OneRate() Rate { return Rate{ratio: oneRatio} }

func NewRate(numerator, denominator int64) (Rate, error) {
	if denominator == 0 {
		return Rate{}, fmt.Errorf("%w: denominador zero", ErrRate)
	}
	return Rate{ratio: big.NewRat(numerator, denominator)}, nil
}

// ParseRate reads a plain decimal, such as "-0.050788", exactly.
func ParseRate(text string) (Rate, error) {
	if !decimalText.MatchString(text) {
		return Rate{}, fmt.Errorf("%w: %q", ErrRate, text)
	}
	ratio, _ := new(big.Rat).SetString(text)
	return Rate{ratio: ratio}, nil
}

// ParsePercentage reads a plain decimal in percent: "0.050788" is 0.00050788.
func ParsePercentage(text string) (Rate, error) {
	rate, err := ParseRate(text)
	if err != nil {
		return Rate{}, err
	}
	return rate.Multiply(Rate{ratio: onePercent}), nil
}

func (r Rate) Add(other Rate) Rate {
	return Rate{ratio: new(big.Rat).Add(r.value(), other.value())}
}

func (r Rate) Subtract(other Rate) Rate {
	return Rate{ratio: new(big.Rat).Sub(r.value(), other.value())}
}

func (r Rate) Multiply(other Rate) Rate {
	return Rate{ratio: new(big.Rat).Mul(r.value(), other.value())}
}

func (r Rate) Equal(other Rate) bool { return r.value().Cmp(other.value()) == 0 }

// Ratio returns a copy, so the caller cannot change the rate.
func (r Rate) Ratio() *big.Rat { return new(big.Rat).Set(r.value()) }

// String writes the rate with eight decimal places, rounded half to even.
func (r Rate) String() string {
	units := roundHalfEven(new(big.Rat).Mul(r.value(), rateScale))
	return decimalOf(units)
}

func (r Rate) value() *big.Rat {
	if r.ratio == nil {
		return zeroRatio
	}
	return r.ratio
}

func decimalOf(units *big.Int) string {
	digits := fmt.Sprintf("%0*s", ratePlaces+1, new(big.Int).Abs(units).String())
	whole, fraction := digits[:len(digits)-ratePlaces], digits[len(digits)-ratePlaces:]
	sign := strings.Repeat("-", max(0, -units.Sign()))
	return sign + whole + "." + fraction
}

// roundHalfEven rounds to the nearest integer, and a half to the even one, so
// rounding many amounts does not drift up or down.
func roundHalfEven(x *big.Rat) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(x.Num(), x.Denom(), new(big.Int))
	twiceRemainder := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1)
	comparison := twiceRemainder.Cmp(x.Denom())
	if comparison < 0 || (comparison == 0 && quotient.Bit(0) == 0) {
		return quotient
	}
	return quotient.Add(quotient, big.NewInt(int64(x.Sign())))
}
