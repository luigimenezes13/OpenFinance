package persistence_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

var profileOptions = cmp.Options{
	cmp.AllowUnexported(shared.InvestorID{}),
	cmp.Comparer(func(a, b profile.Answers) bool { return a == b }),
	cmp.Comparer(func(a, b profile.RiskProfile) bool { return a == b }),
	cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) }),
}

func assessProfile(t *testing.T, investor shared.InvestorID, objective, reserve, horizon, knowledge string, at time.Time) *profile.InvestorProfile {
	t.Helper()
	answers := profile.NewAnswers(
		mustID(profile.ParseObjective(objective)),
		profile.NewFinancialSituation(mustID(profile.ParseEmergencyReserve(reserve)), mustID(profile.ParseHorizon(horizon))),
		mustID(profile.ParseKnowledge(knowledge)),
	)
	assessed, err := profile.Assess(investor, answers, at)
	if err != nil {
		t.Fatalf("Assess() error = %v", err)
	}
	return assessed
}

func TestInvestorProfiles(t *testing.T) {
	db := postgrestest.New(t)
	repository := persistence.NewInvestorProfiles(db)
	ana := mustID(shared.NewInvestorID(uuid.New()))
	bia := mustID(shared.NewInvestorID(uuid.New()))
	first := assessProfile(t, ana, "growth", "no", "over_5_years", "experienced", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	other := assessProfile(t, bia, "preserve", "yes", "under_2_years", "none", time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	for _, p := range []*profile.InvestorProfile{first, other} {
		if err := repository.Save(t.Context(), p); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	t.Run("should find the profile of the investor as it was assessed", func(t *testing.T) {
		got := mustID(repository.ByInvestor(t.Context(), ana))
		if diff := cmp.Diff(first.Memento(), got.Memento(), profileOptions); diff != "" {
			t.Errorf("ByInvestor() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should find no profile of an investor who never answered", func(t *testing.T) {
		if _, err := repository.ByInvestor(t.Context(), mustID(shared.NewInvestorID(uuid.New()))); !errors.Is(err, profile.ErrNotAssessed) {
			t.Errorf("ByInvestor() error = %v, want ErrNotAssessed", err)
		}
	})
	t.Run("should replace the profile when the investor answers again, and keep the others", func(t *testing.T) {
		again := assessProfile(t, ana, "income", "yes", "2_to_5_years", "basic", time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC))
		if err := repository.Save(t.Context(), again); err != nil {
			t.Fatalf("Save() again error = %v", err)
		}
		got := mustID(repository.ByInvestor(t.Context(), ana))
		if diff := cmp.Diff(again.Memento(), got.Memento(), profileOptions); diff != "" {
			t.Errorf("ByInvestor() after answering again mismatch (-want +got):\n%s", diff)
		}
		var rows int
		if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM portfolio_investor_profiles`).Scan(&rows); err != nil || rows != 2 {
			t.Errorf("rows = %d, %v, want one profile per investor", rows, err)
		}
	})

	refusals := []struct {
		name   string
		change string
	}{
		{"should refuse an objective that is not an answer", `UPDATE portfolio_investor_profiles SET objective = 'speculate'`},
		{"should refuse an emergency reserve that is not an answer", `UPDATE portfolio_investor_profiles SET emergency_reserve = 'maybe'`},
		{"should refuse a horizon that is not an answer", `UPDATE portfolio_investor_profiles SET horizon = 'soon'`},
		{"should refuse a knowledge that is not an answer", `UPDATE portfolio_investor_profiles SET knowledge = 'expert'`},
		{"should refuse a risk profile that does not exist", `UPDATE portfolio_investor_profiles SET risk_profile = 'aggressive'`},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := db.ExecContext(t.Context(), tt.change); err == nil {
				t.Errorf("%s succeeded, want the table to refuse it", tt.change)
			}
		})
	}
}
