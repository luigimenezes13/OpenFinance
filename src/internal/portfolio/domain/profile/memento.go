package profile

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Memento is the state of an InvestorProfile, for the repository to store and
// load.
type Memento struct {
	Investor    shared.InvestorID
	Answers     Answers
	RiskProfile RiskProfile
	AssessedAt  time.Time
}

func (p *InvestorProfile) Memento() Memento {
	return Memento{Investor: p.investor, Answers: p.answers, RiskProfile: p.riskProfile, AssessedAt: p.assessedAt}
}

// FromMemento brings back a stored profile with the risk profile it was
// assessed with, not scored again: changing the scoring changes the profiles
// assessed afterwards, never the ones the investors already have. It records
// no event.
func FromMemento(m Memento) *InvestorProfile {
	return &InvestorProfile{investor: m.Investor, answers: m.Answers, riskProfile: m.RiskProfile, assessedAt: m.AssessedAt}
}
