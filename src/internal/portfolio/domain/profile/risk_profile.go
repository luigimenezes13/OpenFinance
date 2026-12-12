package profile

import (
	"fmt"
	"math"
	"slices"
)

// RiskProfile is how much risk the investor can bear, from conservative to
// bold.
type RiskProfile struct {
	code string
	rank int
}

var (
	Conservative = RiskProfile{"conservative", 0}
	Moderate     = RiskProfile{"moderate", 1}
	Bold         = RiskProfile{"bold", 2}
)

var riskProfilesByRank = []RiskProfile{Conservative, Moderate, Bold}

func ParseRiskProfile(code string) (RiskProfile, error) {
	index := slices.IndexFunc(riskProfilesByRank, func(candidate RiskProfile) bool { return candidate.code == code })
	if index < 0 {
		return RiskProfile{}, fmt.Errorf("%w: %q", ErrRiskProfile, code)
	}
	return riskProfilesByRank[index], nil
}

func (r RiskProfile) Code() string { return r.code }

func (r RiskProfile) String() string { return r.code }

func (r RiskProfile) cappedAt(ceiling RiskProfile) RiskProfile {
	return riskProfilesByRank[min(r.rank, ceiling.rank)]
}

type scoreBand struct {
	upTo        int
	riskProfile RiskProfile
}

// scoreBands turn the points of the answers into a risk profile. The answers
// sum from 0 to 11 points: up to 3 is conservative, 4 to 7 is moderate, and 8
// or more is bold. The thresholds are a placeholder that waits on a product
// decision, not a calibrated scale.
var scoreBands = []scoreBand{
	{upTo: 3, riskProfile: Conservative},
	{upTo: 7, riskProfile: Moderate},
	{upTo: math.MaxInt, riskProfile: Bold},
}

func scored(points int) RiskProfile {
	index := slices.IndexFunc(scoreBands, func(band scoreBand) bool { return points <= band.upTo })
	return scoreBands[index].riskProfile
}
