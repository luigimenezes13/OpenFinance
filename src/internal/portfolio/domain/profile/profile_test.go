package profile_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func on(year int, month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(year, month, number, 0, 0, 0, 0, time.UTC))
}

var (
	ana        = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	assessedAt = time.Date(2026, time.December, 11, 15, 30, 0, 0, time.UTC)
)

func answers(objective, reserve, horizon, knowledge string) profile.Answers {
	return profile.NewAnswers(
		must(profile.ParseObjective(objective)),
		profile.NewFinancialSituation(must(profile.ParseEmergencyReserve(reserve)), must(profile.ParseHorizon(horizon))),
		must(profile.ParseKnowledge(knowledge)),
	)
}

func TestAnswerPoints(t *testing.T) {
	tests := []struct {
		name string
		got  int
		want int
	}{
		{"should score preserving the money with no point", must(profile.ParseObjective("preserve")).Points(), 0},
		{"should score an income with two points", must(profile.ParseObjective("income")).Points(), 2},
		{"should score growth with four points", must(profile.ParseObjective("growth")).Points(), 4},
		{"should score a missing emergency reserve with no point", must(profile.ParseEmergencyReserve("no")).Points(), 0},
		{"should score a kept emergency reserve with one point", must(profile.ParseEmergencyReserve("yes")).Points(), 1},
		{"should score money needed in under two years with no point", must(profile.ParseHorizon("under_2_years")).Points(), 0},
		{"should score money needed in two to five years with two points", must(profile.ParseHorizon("2_to_5_years")).Points(), 2},
		{"should score money needed in over five years with four points", must(profile.ParseHorizon("over_5_years")).Points(), 4},
		{"should score no knowledge with no point", must(profile.ParseKnowledge("none")).Points(), 0},
		{"should score basic knowledge with one point", must(profile.ParseKnowledge("basic")).Points(), 1},
		{"should score experience with two points", must(profile.ParseKnowledge("experienced")).Points(), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("Points() = %d, want %d", tt.got, tt.want)
			}
		})
	}
}

func TestParseAnswers(t *testing.T) {
	refusals := []struct {
		name  string
		parse func() error
	}{
		{"should refuse an objective it does not know", func() error { _, err := profile.ParseObjective("speculate"); return err }},
		{"should refuse an emergency reserve answer it does not know", func() error { _, err := profile.ParseEmergencyReserve("maybe"); return err }},
		{"should refuse a horizon it does not know", func() error { _, err := profile.ParseHorizon("10_years"); return err }},
		{"should refuse a knowledge it does not know", func() error { _, err := profile.ParseKnowledge("expert"); return err }},
		{"should refuse an empty answer", func() error { _, err := profile.ParseObjective(""); return err }},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.parse(); !errors.Is(err, profile.ErrAnswer) {
				t.Errorf("parse error = %v, want ErrAnswer", err)
			}
		})
	}
}

func TestParseRiskProfile(t *testing.T) {
	for _, want := range []profile.RiskProfile{profile.Conservative, profile.Moderate, profile.Bold} {
		t.Run("should read the code of "+want.Code(), func(t *testing.T) {
			if got, err := profile.ParseRiskProfile(want.Code()); err != nil || got != want {
				t.Errorf("ParseRiskProfile(%q) = %s, %v, want %s", want.Code(), got, err, want)
			}
		})
	}
	t.Run("should refuse a risk profile it does not know", func(t *testing.T) {
		if _, err := profile.ParseRiskProfile("aggressive"); !errors.Is(err, profile.ErrRiskProfile) {
			t.Errorf("ParseRiskProfile() error = %v, want ErrRiskProfile", err)
		}
	})
}

func TestAssessRiskProfile(t *testing.T) {
	tests := []struct {
		name    string
		answers profile.Answers
		want    profile.RiskProfile
	}{
		{"should be conservative with no point at all", answers("preserve", "no", "under_2_years", "none"), profile.Conservative},
		{"should be conservative up to three points", answers("income", "yes", "under_2_years", "none"), profile.Conservative},
		{"should be moderate from four points", answers("preserve", "yes", "2_to_5_years", "basic"), profile.Moderate},
		{"should be moderate up to seven points", answers("growth", "yes", "under_2_years", "experienced"), profile.Moderate},
		{"should be bold from eight points", answers("growth", "yes", "2_to_5_years", "basic"), profile.Bold},
		{"should be bold with every point", answers("growth", "yes", "over_5_years", "experienced"), profile.Bold},
		{"should never be above moderate without an emergency reserve", answers("growth", "no", "over_5_years", "experienced"), profile.Moderate},
		{"should never be above moderate without knowledge", answers("growth", "yes", "over_5_years", "none"), profile.Moderate},
		{"should keep a conservative score conservative whatever caps it", answers("preserve", "no", "2_to_5_years", "none"), profile.Conservative},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := must(profile.Assess(ana, tt.answers, assessedAt)).RiskProfile()
			if got != tt.want {
				t.Errorf("RiskProfile() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAssessRefuses(t *testing.T) {
	tests := []struct {
		name     string
		investor shared.InvestorID
		answers  profile.Answers
		want     error
	}{
		{"should refuse an investor without identity", shared.InvestorID{}, answers("growth", "yes", "over_5_years", "basic"), shared.ErrIdentity},
		{"should refuse answers that were never given", ana, profile.Answers{}, profile.ErrAnswer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := profile.Assess(tt.investor, tt.answers, assessedAt); !errors.Is(err, tt.want) {
				t.Errorf("Assess() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAssessRecordsInvestorProfileAssessed(t *testing.T) {
	assessed := must(profile.Assess(ana, answers("growth", "yes", "over_5_years", "basic"), assessedAt))

	t.Run("should record that the profile was assessed, once", func(t *testing.T) {
		recorded := assessed.RecordedEvents()
		if len(recorded) != 1 {
			t.Fatalf("RecordedEvents() = %v, want one event", recorded)
		}
		event, isAssessed := recorded[0].(profile.InvestorProfileAssessed)
		if !isAssessed {
			t.Fatalf("RecordedEvents()[0] = %T, want InvestorProfileAssessed", recorded[0])
		}
		got := []any{event.Name(), event.Investor(), event.RiskProfile(), event.ValidUntil(), event.OccurredAt()}
		want := []any{"InvestorProfileAssessed", ana, profile.Bold, on(2028, time.December, 10), assessedAt}
		if diff := cmp.Diff(want, got, cmp.AllowUnexported(shared.InvestorID{}, profile.RiskProfile{}, shared.Date{})); diff != "" {
			t.Errorf("event mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should forget the event once pulled", func(t *testing.T) {
		if got := assessed.RecordedEvents(); len(got) != 0 {
			t.Errorf("RecordedEvents() again = %v, want none", got)
		}
	})
}

func TestValidity(t *testing.T) {
	assessed := must(profile.Assess(ana, answers("growth", "yes", "over_5_years", "basic"), assessedAt))
	tests := []struct {
		name string
		day  shared.Date
		want bool
	}{
		{"should be valid on the day it was assessed", on(2026, time.December, 11), true},
		{"should be valid on the last day of the twenty-fourth month", on(2028, time.December, 10), true},
		{"should expire twenty-four months after it was assessed", on(2028, time.December, 11), false},
		{"should stay expired afterwards", on(2030, time.January, 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := assessed.IsValidOn(tt.day); got != tt.want {
				t.Errorf("IsValidOn(%s) = %t, want %t", tt.day, got, tt.want)
			}
		})
	}
	t.Run("should tell the last valid day", func(t *testing.T) {
		if got := assessed.ValidUntil(); !got.Equal(on(2028, time.December, 10)) {
			t.Errorf("ValidUntil() = %s, want 2028-12-10", got)
		}
	})
}

func TestRiskProfileOn(t *testing.T) {
	assessed := must(profile.Assess(ana, answers("income", "yes", "2_to_5_years", "basic"), assessedAt))

	t.Run("should give the risk profile while it is valid", func(t *testing.T) {
		if got, err := assessed.RiskProfileOn(on(2027, time.June, 1)); err != nil || got != profile.Moderate {
			t.Errorf("RiskProfileOn() = %s, %v, want moderate", got, err)
		}
	})
	t.Run("should refuse to give the risk profile once it expired", func(t *testing.T) {
		if _, err := assessed.RiskProfileOn(on(2028, time.December, 11)); !errors.Is(err, profile.ErrExpired) {
			t.Errorf("RiskProfileOn() error = %v, want ErrExpired", err)
		}
	})
}

func TestMemento(t *testing.T) {
	options := cmp.Options{
		cmp.AllowUnexported(shared.InvestorID{}),
		cmp.Comparer(func(a, b profile.Answers) bool { return a == b }),
		cmp.Comparer(func(a, b profile.RiskProfile) bool { return a == b }),
	}
	assessed := must(profile.Assess(ana, answers("growth", "no", "over_5_years", "experienced"), assessedAt))

	t.Run("should bring back the same profile, without recording an event", func(t *testing.T) {
		restored := profile.FromMemento(assessed.Memento())
		if diff := cmp.Diff(assessed.Memento(), restored.Memento(), options); diff != "" {
			t.Errorf("FromMemento() mismatch (-want +got):\n%s", diff)
		}
		if got := restored.RecordedEvents(); len(got) != 0 {
			t.Errorf("RecordedEvents() = %v, want none", got)
		}
	})
	t.Run("should keep the risk profile that was assessed", func(t *testing.T) {
		m := assessed.Memento()
		m.RiskProfile = profile.Conservative
		if got := profile.FromMemento(m).RiskProfile(); got != profile.Conservative {
			t.Errorf("RiskProfile() = %s, want the stored conservative", got)
		}
	})
}

var _ events.Event = profile.InvestorProfileAssessed{}
