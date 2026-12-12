package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

// InvestorProfiles stores one profile per investor. Saving a profile again
// replaces the answers, the risk profile and the day it was assessed.
type InvestorProfiles struct {
	db *sql.DB
}

var _ profile.Repository = (*InvestorProfiles)(nil)

func NewInvestorProfiles(db *sql.DB) *InvestorProfiles {
	return &InvestorProfiles{db: db}
}

func (r *InvestorProfiles) Save(ctx context.Context, p *profile.InvestorProfile) error {
	m := p.Memento()
	situation := m.Answers.FinancialSituation()
	_, err := postgres.Using(ctx, r.db).ExecContext(ctx, `
		INSERT INTO portfolio_investor_profiles (investor_id, objective, emergency_reserve, horizon, knowledge, risk_profile, assessed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (investor_id) DO UPDATE SET
			objective = EXCLUDED.objective, emergency_reserve = EXCLUDED.emergency_reserve, horizon = EXCLUDED.horizon,
			knowledge = EXCLUDED.knowledge, risk_profile = EXCLUDED.risk_profile, assessed_at = EXCLUDED.assessed_at`,
		m.Investor.UUID(), m.Answers.Objective().Code(), situation.EmergencyReserve().Code(), situation.Horizon().Code(),
		m.Answers.Knowledge().Code(), m.RiskProfile.Code(), m.AssessedAt)
	if err != nil {
		return fmt.Errorf("save investor profile: %w", err)
	}
	return nil
}

func (r *InvestorProfiles) ByInvestor(ctx context.Context, investor shared.InvestorID) (*profile.InvestorProfile, error) {
	var row investorProfileRow
	err := postgres.Using(ctx, r.db).QueryRowContext(ctx, `
		SELECT investor_id, objective, emergency_reserve, horizon, knowledge, risk_profile, assessed_at
		FROM portfolio_investor_profiles WHERE investor_id = $1`, investor.UUID()).
		Scan(&row.investor, &row.objective, &row.reserve, &row.horizon, &row.knowledge, &row.riskProfile, &row.assessedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, profile.ErrNotAssessed
	}
	if err != nil {
		return nil, fmt.Errorf("select investor profile: %w", err)
	}
	m, err := row.memento()
	if err != nil {
		return nil, fmt.Errorf("read investor profile: %w", err)
	}
	return profile.FromMemento(m), nil
}

type investorProfileRow struct {
	investor                                            uuid.UUID
	objective, reserve, horizon, knowledge, riskProfile string
	assessedAt                                          time.Time
}

func (row investorProfileRow) memento() (profile.Memento, error) {
	var reader valueReader
	situation := profile.NewFinancialSituation(
		readValue(&reader, profile.ParseEmergencyReserve, row.reserve),
		readValue(&reader, profile.ParseHorizon, row.horizon),
	)
	m := profile.Memento{
		Investor: readValue(&reader, shared.NewInvestorID, row.investor),
		Answers: profile.NewAnswers(
			readValue(&reader, profile.ParseObjective, row.objective),
			situation,
			readValue(&reader, profile.ParseKnowledge, row.knowledge),
		),
		RiskProfile: readValue(&reader, profile.ParseRiskProfile, row.riskProfile),
		AssessedAt:  row.assessedAt,
	}
	return m, reader.failed
}
