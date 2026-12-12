package assessinvestorprofile_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessinvestorprofile"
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

var (
	ana   = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	first = time.Date(2026, time.December, 11, 9, 0, 0, 0, time.UTC)
	later = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func TestAssess(t *testing.T) {
	profiles := &memory.InvestorProfiles{}
	unitOfWork := &memory.UnitOfWork{}
	at := &clock{first}
	assessor := assessinvestorprofile.New(profiles, unitOfWork, at.Now)

	t.Run("should assess the profile from the answers, store it and publish that it was assessed", func(t *testing.T) {
		got := must(assessor.Assess(t.Context(), ana, assessinvestorprofile.Answers{Objective: "growth", EmergencyReserve: "yes", Horizon: "over_5_years", Knowledge: "basic"}))
		want := view.InvestorProfile{
			Objective: "growth", EmergencyReserve: "yes", Horizon: "over_5_years", Knowledge: "basic",
			RiskProfile: "bold", AssessedAt: first, ValidUntil: time.Date(2028, time.December, 10, 0, 0, 0, 0, time.UTC),
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
		if stored := must(profiles.ByInvestor(t.Context(), ana)); stored.RiskProfile() != profile.Bold {
			t.Errorf("stored risk profile = %s, want bold", stored.RiskProfile())
		}
		if diff := cmp.Diff([]string{"InvestorProfileAssessed"}, unitOfWork.Names()); diff != "" {
			t.Errorf("committed events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should replace the profile when the investor answers again, and publish it again", func(t *testing.T) {
		at.now = later
		got := must(assessor.Assess(t.Context(), ana, assessinvestorprofile.Answers{Objective: "preserve", EmergencyReserve: "no", Horizon: "under_2_years", Knowledge: "none"}))
		if got.RiskProfile != "conservative" || !got.AssessedAt.Equal(later) {
			t.Errorf("Assess() again = %+v, want conservative assessed later", got)
		}
		if stored := must(profiles.ByInvestor(t.Context(), ana)); stored.RiskProfile() != profile.Conservative {
			t.Errorf("stored risk profile = %s, want the conservative that replaced it", stored.RiskProfile())
		}
		if diff := cmp.Diff([]string{"InvestorProfileAssessed", "InvestorProfileAssessed"}, unitOfWork.Names()); diff != "" {
			t.Errorf("committed events mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestAssessRefuses(t *testing.T) {
	tests := []struct {
		name    string
		answers assessinvestorprofile.Answers
	}{
		{"should refuse an objective it does not know", assessinvestorprofile.Answers{Objective: "speculate", EmergencyReserve: "yes", Horizon: "over_5_years", Knowledge: "basic"}},
		{"should refuse an emergency reserve answer it does not know", assessinvestorprofile.Answers{Objective: "growth", EmergencyReserve: "maybe", Horizon: "over_5_years", Knowledge: "basic"}},
		{"should refuse a horizon it does not know", assessinvestorprofile.Answers{Objective: "growth", EmergencyReserve: "yes", Horizon: "someday", Knowledge: "basic"}},
		{"should refuse a knowledge it does not know", assessinvestorprofile.Answers{Objective: "growth", EmergencyReserve: "yes", Horizon: "over_5_years", Knowledge: "expert"}},
		{"should refuse a questionnaire left unanswered", assessinvestorprofile.Answers{}},
	}
	for _, tt := range tests {
		t.Run(tt.name+", storing and publishing nothing", func(t *testing.T) {
			profiles := &memory.InvestorProfiles{}
			unitOfWork := &memory.UnitOfWork{}
			assessor := assessinvestorprofile.New(profiles, unitOfWork, func() time.Time { return first })
			if _, err := assessor.Assess(t.Context(), ana, tt.answers); !errors.Is(err, profile.ErrAnswer) {
				t.Errorf("Assess() error = %v, want ErrAnswer", err)
			}
			if _, err := profiles.ByInvestor(t.Context(), ana); !errors.Is(err, profile.ErrNotAssessed) {
				t.Errorf("ByInvestor() error = %v, want nothing stored", err)
			}
			if got := unitOfWork.Names(); len(got) != 0 {
				t.Errorf("committed %v, want nothing", got)
			}
		})
	}
}
