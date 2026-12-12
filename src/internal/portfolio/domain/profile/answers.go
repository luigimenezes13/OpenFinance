package profile

import (
	"fmt"
	"slices"
)

// answer is one closed answer of the questionnaire. It knows its points, and
// the highest risk profile that an investor who gives it may reach.
type answer struct {
	code    string
	points  int
	ceiling RiskProfile
}

func (a answer) Code() string { return a.code }

func (a answer) Points() int { return a.points }

func (a answer) isMissing() bool { return a.code == "" }

type Objective struct{ answer }

var (
	Preserve = Objective{answer{"preserve", 0, Bold}}
	Income   = Objective{answer{"income", 2, Bold}}
	Growth   = Objective{answer{"growth", 4, Bold}}
)

// EmergencyReserve tells whether the investor keeps money aside for an
// emergency. An investor without it is never above moderate: a loss could
// force a sale at the worst moment.
type EmergencyReserve struct{ answer }

var (
	ReserveKept    = EmergencyReserve{answer{"yes", 1, Bold}}
	ReserveMissing = EmergencyReserve{answer{"no", 0, Moderate}}
)

// Horizon is how soon the investor needs the money.
type Horizon struct{ answer }

var (
	UnderTwoYears  = Horizon{answer{"under_2_years", 0, Bold}}
	TwoToFiveYears = Horizon{answer{"2_to_5_years", 2, Bold}}
	OverFiveYears  = Horizon{answer{"over_5_years", 4, Bold}}
)

// Knowledge is what the investor knows of investments. An investor with none
// is never above moderate: a bold portfolio needs an investor who understands
// what can go wrong.
type Knowledge struct{ answer }

var (
	NoKnowledge    = Knowledge{answer{"none", 0, Moderate}}
	BasicKnowledge = Knowledge{answer{"basic", 1, Bold}}
	Experienced    = Knowledge{answer{"experienced", 2, Bold}}
)

func ParseObjective(code string) (Objective, error) {
	return parse(code, Preserve, Income, Growth)
}

func ParseEmergencyReserve(code string) (EmergencyReserve, error) {
	return parse(code, ReserveKept, ReserveMissing)
}

func ParseHorizon(code string) (Horizon, error) {
	return parse(code, UnderTwoYears, TwoToFiveYears, OverFiveYears)
}

func ParseKnowledge(code string) (Knowledge, error) {
	return parse(code, NoKnowledge, BasicKnowledge, Experienced)
}

type coded interface {
	Code() string
}

func parse[T coded](code string, known ...T) (T, error) {
	for _, candidate := range known {
		if candidate.Code() == code {
			return candidate, nil
		}
	}
	var none T
	return none, fmt.Errorf("%w: %q", ErrAnswer, code)
}

// FinancialSituation is the second dimension of the questionnaire: whether
// the investor keeps an emergency reserve, and how soon the money is needed.
type FinancialSituation struct {
	reserve EmergencyReserve
	horizon Horizon
}

func NewFinancialSituation(reserve EmergencyReserve, horizon Horizon) FinancialSituation {
	return FinancialSituation{reserve: reserve, horizon: horizon}
}

func (f FinancialSituation) EmergencyReserve() EmergencyReserve { return f.reserve }

func (f FinancialSituation) Horizon() Horizon { return f.horizon }

// Answers are what the investor answered in the three dimensions of Res. CVM
// 30, art. 3.
type Answers struct {
	objective Objective
	situation FinancialSituation
	knowledge Knowledge
}

func NewAnswers(objective Objective, situation FinancialSituation, knowledge Knowledge) Answers {
	return Answers{objective: objective, situation: situation, knowledge: knowledge}
}

func (a Answers) Objective() Objective { return a.objective }

func (a Answers) FinancialSituation() FinancialSituation { return a.situation }

func (a Answers) Knowledge() Knowledge { return a.knowledge }

func (a Answers) each() []answer {
	return []answer{a.objective.answer, a.situation.reserve.answer, a.situation.horizon.answer, a.knowledge.answer}
}

func (a Answers) requireGiven() error {
	if slices.ContainsFunc(a.each(), answer.isMissing) {
		return fmt.Errorf("%w: falta responder uma pergunta", ErrAnswer)
	}
	return nil
}

// riskProfile sums the points of the answers into a risk profile (see
// scoreBands), then caps it at the lowest ceiling of any answer: without an
// emergency reserve or without knowledge, the investor is never above
// moderate, whatever the points.
func (a Answers) riskProfile() RiskProfile {
	points := 0
	ceiling := Bold
	for _, given := range a.each() {
		points += given.points
		ceiling = ceiling.cappedAt(given.ceiling)
	}
	return scored(points).cappedAt(ceiling)
}
