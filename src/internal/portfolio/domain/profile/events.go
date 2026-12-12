package profile

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type InvestorProfileAssessed struct {
	investor    shared.InvestorID
	riskProfile RiskProfile
	validUntil  shared.Date
	occurredAt  time.Time
}

func (e InvestorProfileAssessed) Name() string { return "InvestorProfileAssessed" }

func (e InvestorProfileAssessed) OccurredAt() time.Time { return e.occurredAt }

func (e InvestorProfileAssessed) Investor() shared.InvestorID { return e.investor }

func (e InvestorProfileAssessed) RiskProfile() RiskProfile { return e.riskProfile }

func (e InvestorProfileAssessed) ValidUntil() shared.Date { return e.validUntil }
