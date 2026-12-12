package drift

import (
	"fmt"
	"math/big"
	"regexp"
)

var decimalText = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Share is an exact part of the portfolio: 0.25 is 25%. A difference of
// shares is a share too, and may be negative.
type Share struct {
	ratio *big.Rat
}

// ParseShare reads a plain decimal, such as "0.25000000", exactly.
func ParseShare(text string) (Share, error) {
	if !decimalText.MatchString(text) {
		return Share{}, fmt.Errorf("%w: %q", ErrShare, text)
	}
	ratio, _ := new(big.Rat).SetString(text)
	return Share{ratio: ratio}, nil
}

// PercentagePoints is the share of the given points of a hundred.
func PercentagePoints(points int64) Share {
	return Share{ratio: big.NewRat(points, 100)}
}

// Ratio returns a copy, so the caller cannot change the share.
func (s Share) Ratio() *big.Rat { return new(big.Rat).Set(s.value()) }

// IsFartherThan compares the distances from zero, whatever the signs.
func (s Share) IsFartherThan(other Share) bool {
	return s.distance().Cmp(other.distance()) > 0
}

func (s Share) distance() *big.Rat { return new(big.Rat).Abs(s.value()) }

func (s Share) value() *big.Rat {
	if s.ratio == nil {
		return new(big.Rat)
	}
	return s.ratio
}

// AssetClass is a broad group of holdings the allocation is compared by.
type AssetClass struct {
	code string
}

var (
	FixedIncome    = AssetClass{"fixed_income"}
	Funds          = AssetClass{"funds"}
	VariableIncome = AssetClass{"variable_income"}
	Other          = AssetClass{"other"}
)

var assetClasses = map[string]AssetClass{
	FixedIncome.code:    FixedIncome,
	Funds.code:          Funds,
	VariableIncome.code: VariableIncome,
	Other.code:          Other,
}

func ParseAssetClass(code string) (AssetClass, error) {
	class, known := assetClasses[code]
	if !known {
		return AssetClass{}, fmt.Errorf("%w: %q", ErrAssetClass, code)
	}
	return class, nil
}

func (c AssetClass) Code() string { return c.code }

func (c AssetClass) String() string { return c.code }

// RiskProfile is the risk profile of the investor the reference allocation
// comes from.
type RiskProfile struct {
	code string
}

var (
	Conservative = RiskProfile{"conservative"}
	Moderate     = RiskProfile{"moderate"}
	Bold         = RiskProfile{"bold"}
)

var riskProfiles = map[string]RiskProfile{
	Conservative.code: Conservative,
	Moderate.code:     Moderate,
	Bold.code:         Bold,
}

func ParseRiskProfile(code string) (RiskProfile, error) {
	riskProfile, known := riskProfiles[code]
	if !known {
		return RiskProfile{}, fmt.Errorf("%w: %q", ErrRiskProfile, code)
	}
	return riskProfile, nil
}

func (r RiskProfile) Code() string { return r.code }

func (r RiskProfile) String() string { return r.code }
