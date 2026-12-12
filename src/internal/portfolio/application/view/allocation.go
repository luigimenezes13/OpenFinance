package view

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/allocation"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// InvestorProfile has ValidUntil at the start of the last valid day, in UTC.
type InvestorProfile struct {
	Objective        string
	EmergencyReserve string
	Horizon          string
	Knowledge        string
	RiskProfile      string
	AssessedAt       time.Time
	ValidUntil       time.Time
}

func FromInvestorProfile(p *profile.InvestorProfile) InvestorProfile {
	m := p.Memento()
	situation := m.Answers.FinancialSituation()
	return InvestorProfile{
		Objective:        m.Answers.Objective().Code(),
		EmergencyReserve: situation.EmergencyReserve().Code(),
		Horizon:          situation.Horizon().Code(),
		Knowledge:        m.Answers.Knowledge().Code(),
		RiskProfile:      m.RiskProfile.Code(),
		AssessedAt:       m.AssessedAt,
		ValidUntil:       p.ValidUntil().Time(),
	}
}

// AllocationDrift has money in cents and shares as decimal text with eight
// places.
type AllocationDrift struct {
	RiskProfile       string
	Currency          string
	Total             int64
	Classes           []ClassDrift
	LeftOutCurrencies []string
}

type ClassDrift struct {
	Class           string
	Value           int64
	CurrentShare    string
	TargetShare     string
	ShareDifference string
	ValueDifference int64
}

func FromDrift(drift allocation.Drift) AllocationDrift {
	total := drift.Total()
	classes := []ClassDrift{}
	drift.Each(func(c allocation.ClassDrift) { classes = append(classes, fromClassDrift(c)) })
	return AllocationDrift{
		RiskProfile:       drift.RiskProfile().Code(),
		Currency:          total.Currency().Code(),
		Total:             total.Cents(),
		Classes:           classes,
		LeftOutCurrencies: codesOf(drift.LeftOutCurrencies()),
	}
}

func fromClassDrift(c allocation.ClassDrift) ClassDrift {
	return ClassDrift{
		Class:           c.Class().Code(),
		Value:           c.Value().Cents(),
		CurrentShare:    c.CurrentShare().String(),
		TargetShare:     c.TargetShare().String(),
		ShareDifference: c.ShareDifference().String(),
		ValueDifference: c.ValueDifference().Cents(),
	}
}

func codesOf(currencies []shared.Currency) []string {
	codes := []string{}
	for _, currency := range currencies {
		codes = append(codes, currency.Code())
	}
	return codes
}
