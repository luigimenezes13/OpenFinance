package allocation_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/allocation"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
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
	ana        = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	assessedAt = time.Date(2026, time.December, 11, 9, 0, 0, 0, time.UTC)
	today      = shared.DateOf(assessedAt)
)

func assessed(objective, reserve, horizon, knowledge string) *profile.InvestorProfile {
	answers := profile.NewAnswers(
		must(profile.ParseObjective(objective)),
		profile.NewFinancialSituation(must(profile.ParseEmergencyReserve(reserve)), must(profile.ParseHorizon(horizon))),
		must(profile.ParseKnowledge(knowledge)),
	)
	return must(profile.Assess(ana, answers, assessedAt))
}

var (
	conservative = assessed("preserve", "no", "under_2_years", "none")
	moderate     = assessed("income", "yes", "2_to_5_years", "basic")
	bold         = assessed("growth", "yes", "over_5_years", "experienced")
)

type position struct {
	kind  holding.Kind
	cents int64
	in    shared.Currency
}

func byKind(positions ...position) holding.Subtotals {
	connectionID := must(connection.NewID(uuid.New()))
	var holdings []*holding.Holding
	for _, p := range positions {
		h := must(holding.Open(must(holding.NewID(uuid.New())), ana, connectionID, uuid.NewString(), "posição", p.kind, p.in))
		amount := p.in.Cents(p.cents)
		if err := h.Record(must(holding.NewPositionSnapshot(today, amount, amount, p.in.Cents(0)))); err != nil {
			panic(err)
		}
		holdings = append(holdings, h)
	}
	return holding.NewHoldings(holdings...).Consolidate(connection.NewConnections()).ByKind()
}

type classDrift struct {
	Class           string
	Value           int64
	CurrentShare    string
	TargetShare     string
	ShareDifference string
	ValueDifference int64
}

func classesOf(drift allocation.Drift) []classDrift {
	var classes []classDrift
	drift.Each(func(c allocation.ClassDrift) {
		classes = append(classes, classDrift{
			c.Class().Code(), c.Value().Cents(), c.CurrentShare().String(), c.TargetShare().String(),
			c.ShareDifference().String(), c.ValueDifference().Cents(),
		})
	})
	return classes
}

func TestMeasure(t *testing.T) {
	tests := []struct {
		name      string
		investor  *profile.InvestorProfile
		portfolio holding.Subtotals
		wantTotal int64
		want      []classDrift
	}{
		{
			"should compare a moderate investor to 60/20/20/0, grouping the kinds of each asset class",
			moderate,
			byKind(
				position{holding.FixedIncome, 60_000, shared.BRL}, position{holding.Pension, 40_000, shared.BRL},
				position{holding.MutualFund, 20_000, shared.BRL}, position{holding.StructuredNote, 10_000, shared.BRL},
				position{holding.Equity, 15_000, shared.BRL}, position{holding.ETF, 5_000, shared.BRL},
			),
			150_000,
			[]classDrift{
				{"fixed_income", 100_000, "0.66666667", "0.60000000", "0.06666667", 10_000},
				{"funds", 30_000, "0.20000000", "0.20000000", "0.00000000", 0},
				{"variable_income", 20_000, "0.13333333", "0.20000000", "-0.06666667", -10_000},
				{"other", 0, "0.00000000", "0.00000000", "0.00000000", 0},
			},
		},
		{
			"should compare a conservative investor to 85/10/5/0, rounding the target value to the cent, half to the even cent",
			conservative,
			byKind(position{holding.FixedIncome, 10, shared.BRL}),
			10,
			[]classDrift{
				{"fixed_income", 10, "1.00000000", "0.85000000", "0.15000000", 2},
				{"funds", 0, "0.00000000", "0.10000000", "-0.10000000", -1},
				{"variable_income", 0, "0.00000000", "0.05000000", "-0.05000000", 0},
				{"other", 0, "0.00000000", "0.00000000", "0.00000000", 0},
			},
		},
		{
			"should compare a bold investor to 35/25/40/0, and count what has no class as other",
			bold,
			byKind(position{holding.ETF, 40_000, shared.BRL}, position{holding.OtherKind, 10_000, shared.BRL}),
			50_000,
			[]classDrift{
				{"fixed_income", 0, "0.00000000", "0.35000000", "-0.35000000", -17_500},
				{"funds", 0, "0.00000000", "0.25000000", "-0.25000000", -12_500},
				{"variable_income", 40_000, "0.80000000", "0.40000000", "0.40000000", 20_000},
				{"other", 10_000, "0.20000000", "0.00000000", "0.20000000", 10_000},
			},
		},
		{
			"should give an empty portfolio no current share and nothing to compare in money",
			moderate,
			byKind(),
			0,
			[]classDrift{
				{"fixed_income", 0, "0.00000000", "0.60000000", "-0.60000000", 0},
				{"funds", 0, "0.00000000", "0.20000000", "-0.20000000", 0},
				{"variable_income", 0, "0.00000000", "0.20000000", "-0.20000000", 0},
				{"other", 0, "0.00000000", "0.00000000", "0.00000000", 0},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := must(allocation.Measure(tt.investor, today, tt.portfolio))
			if got.Total().Cents() != tt.wantTotal || !got.Total().IsIn(shared.BRL) {
				t.Errorf("Total() = %v, want %d BRL", got.Total(), tt.wantTotal)
			}
			if got.RiskProfile() != tt.investor.RiskProfile() {
				t.Errorf("RiskProfile() = %s, want %s", got.RiskProfile(), tt.investor.RiskProfile())
			}
			if diff := cmp.Diff(tt.want, classesOf(got)); diff != "" {
				t.Errorf("classes mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMeasureLeavesOtherCurrenciesOut(t *testing.T) {
	got := must(allocation.Measure(moderate, today, byKind(
		position{holding.FixedIncome, 10_000, shared.BRL}, position{holding.Equity, 99_999, shared.USD},
	)))

	t.Run("should measure the portfolio in reais only", func(t *testing.T) {
		if got.Total() != shared.BRL.Cents(10_000) {
			t.Errorf("Total() = %v, want 10000 BRL", got.Total())
		}
	})
	t.Run("should tell the currencies it left out", func(t *testing.T) {
		if diff := cmp.Diff([]shared.Currency{shared.USD}, got.LeftOutCurrencies(), cmp.AllowUnexported(shared.Currency{})); diff != "" {
			t.Errorf("LeftOutCurrencies() mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestMeasureRefusesAnExpiredProfile(t *testing.T) {
	t.Run("should refuse to compare against a profile assessed twenty-four months ago", func(t *testing.T) {
		expired := shared.DateOf(time.Date(2028, time.December, 11, 0, 0, 0, 0, time.UTC))
		if _, err := allocation.Measure(moderate, expired, byKind()); !errors.Is(err, profile.ErrExpired) {
			t.Errorf("Measure() error = %v, want ErrExpired", err)
		}
	})
}

func TestTargetAllocation(t *testing.T) {
	for _, risk := range []profile.RiskProfile{profile.Conservative, profile.Moderate, profile.Bold} {
		t.Run("should split exactly 100% among the asset classes of a "+risk.Code()+" investor", func(t *testing.T) {
			target := allocation.TargetAllocationOf(risk)
			sum := shared.ZeroRate()
			for _, class := range allocation.AssetClasses() {
				sum = sum.Add(target.ShareOf(class))
			}
			if !sum.Equal(shared.OneRate()) {
				t.Errorf("sum of the target shares = %s, want exactly 1", sum.Exact())
			}
		})
	}
}

func TestClassOf(t *testing.T) {
	tests := []struct {
		kind holding.Kind
		want allocation.AssetClass
	}{
		{holding.FixedIncome, allocation.FixedIncome},
		{holding.Pension, allocation.FixedIncome},
		{holding.MutualFund, allocation.Funds},
		{holding.StructuredNote, allocation.Funds},
		{holding.Equity, allocation.VariableIncome},
		{holding.ETF, allocation.VariableIncome},
		{holding.OtherKind, allocation.Other},
	}
	for _, tt := range tests {
		t.Run("should class "+tt.kind.Code()+" as "+tt.want.Code(), func(t *testing.T) {
			if got := allocation.ClassOf(tt.kind); got != tt.want {
				t.Errorf("ClassOf(%s) = %s, want %s", tt.kind, got.Code(), tt.want.Code())
			}
		})
	}
}
