package readinvestorprofile_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/readinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func TestRead(t *testing.T) {
	ana := must(shared.NewInvestorID(uuid.New()))
	bia := must(shared.NewInvestorID(uuid.New()))
	assessedAt := time.Date(2026, time.December, 11, 9, 0, 0, 0, time.UTC)
	answers := profile.NewAnswers(profile.Income, profile.NewFinancialSituation(profile.ReserveKept, profile.TwoToFiveYears), profile.BasicKnowledge)
	profiles := &memory.InvestorProfiles{}
	if err := profiles.Save(t.Context(), must(profile.Assess(ana, answers, assessedAt))); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	reader := readinvestorprofile.New(profiles)

	t.Run("should read the profile of the investor", func(t *testing.T) {
		got := must(reader.Read(t.Context(), ana))
		want := view.InvestorProfile{
			Objective: "income", EmergencyReserve: "yes", Horizon: "2_to_5_years", Knowledge: "basic",
			RiskProfile: "moderate", AssessedAt: assessedAt, ValidUntil: time.Date(2028, time.December, 10, 0, 0, 0, 0, time.UTC),
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Read() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should find no profile of an investor who never answered", func(t *testing.T) {
		if _, err := reader.Read(t.Context(), bia); !errors.Is(err, profile.ErrNotAssessed) {
			t.Errorf("Read() error = %v, want ErrNotAssessed", err)
		}
	})
}
