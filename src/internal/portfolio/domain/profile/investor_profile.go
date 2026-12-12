package profile

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

// validityInMonths is how long an assessed profile may be used. After it, the
// investor answers the questionnaire again before any comparison with the
// profile, as Res. CVM 30, art. 5 asks the profile to be kept up to date.
const validityInMonths = 24

// InvestorProfile is the aggregate root of the profile of one investor, who
// is its identity: an investor has one profile, and answering again assesses
// a new one that replaces it.
type InvestorProfile struct {
	investor    shared.InvestorID
	answers     Answers
	riskProfile RiskProfile
	assessedAt  time.Time
	recorder    events.Recorder
}

func Assess(investor shared.InvestorID, answers Answers, assessedAt time.Time) (*InvestorProfile, error) {
	if investor == (shared.InvestorID{}) {
		return nil, shared.ErrIdentity
	}
	if err := answers.requireGiven(); err != nil {
		return nil, err
	}
	p := &InvestorProfile{investor: investor, answers: answers, riskProfile: answers.riskProfile(), assessedAt: assessedAt}
	p.recorder.Record(p.assessed())
	return p, nil
}

func (p *InvestorProfile) assessed() InvestorProfileAssessed {
	return InvestorProfileAssessed{investor: p.investor, riskProfile: p.riskProfile, validUntil: p.ValidUntil(), occurredAt: p.assessedAt}
}

func (p *InvestorProfile) Investor() shared.InvestorID { return p.investor }

func (p *InvestorProfile) RiskProfile() RiskProfile { return p.riskProfile }

// ValidUntil is the last day, in UTC, on which the profile may be used: the
// day before the same day twenty-four months after it was assessed.
func (p *InvestorProfile) ValidUntil() shared.Date {
	return shared.DateOf(p.assessedAt.UTC().AddDate(0, validityInMonths, 0)).AddDays(-1)
}

func (p *InvestorProfile) IsValidOn(day shared.Date) bool {
	return !day.After(p.ValidUntil())
}

// RiskProfileOn is the risk profile for a comparison made on day. An expired
// profile is ErrExpired: it no longer says who the investor is.
func (p *InvestorProfile) RiskProfileOn(day shared.Date) (RiskProfile, error) {
	if !p.IsValidOn(day) {
		return RiskProfile{}, ErrExpired
	}
	return p.riskProfile, nil
}

func (p *InvestorProfile) RecordedEvents() []events.Event { return p.recorder.Pull() }
