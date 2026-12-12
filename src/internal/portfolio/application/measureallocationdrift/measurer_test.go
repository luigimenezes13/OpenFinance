package measureallocationdrift_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureallocationdrift"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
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
	assessedAt = time.Date(2026, time.December, 11, 9, 0, 0, 0, time.UTC)
	today      = shared.DateOf(assessedAt)
)

type portfolio struct {
	t           *testing.T
	connections *memory.Connections
	holdings    *memory.Holdings
	profiles    *memory.InvestorProfiles
}

func newPortfolio(t *testing.T) portfolio {
	return portfolio{t, &memory.Connections{}, &memory.Holdings{}, &memory.InvestorProfiles{}}
}

func (p portfolio) measurer(now time.Time) *measureallocationdrift.Measurer {
	return measureallocationdrift.New(measureallocationdrift.Dependencies{
		Profiles: p.profiles, Connections: p.connections, Holdings: p.holdings, Now: func() time.Time { return now },
	})
}

func (p portfolio) answer(investor shared.InvestorID, answers profile.Answers) {
	if err := p.profiles.Save(p.t.Context(), must(profile.Assess(investor, answers, assessedAt))); err != nil {
		p.t.Fatalf("Save() error = %v", err)
	}
}

func (p portfolio) hold(investor shared.InvestorID, kind holding.Kind, net int64, withdrawn bool) {
	connectionID := must(connection.NewID(uuid.New()))
	if err := p.connections.Add(p.t.Context(), must(connection.Open(connectionID, investor, "mock", uuid.NewString(), "Banco Mock", assessedAt))); err != nil {
		p.t.Fatalf("Add() error = %v", err)
	}
	h := must(holding.Open(must(holding.NewID(uuid.New())), investor, connectionID, uuid.NewString(), "posição", kind, shared.BRL))
	amount := shared.BRL.Cents(net)
	if err := h.Record(must(holding.NewPositionSnapshot(today, amount, amount, shared.BRL.Cents(0)))); err != nil {
		p.t.Fatalf("Record() error = %v", err)
	}
	if withdrawn {
		h.Withdraw(today)
	}
	if err := p.holdings.SaveAll(p.t.Context(), holding.NewHoldings(h)); err != nil {
		p.t.Fatalf("SaveAll() error = %v", err)
	}
}

var moderateAnswers = profile.NewAnswers(profile.Income, profile.NewFinancialSituation(profile.ReserveKept, profile.TwoToFiveYears), profile.BasicKnowledge)

func TestMeasure(t *testing.T) {
	ana := must(shared.NewInvestorID(uuid.New()))
	bia := must(shared.NewInvestorID(uuid.New()))
	p := newPortfolio(t)
	p.answer(ana, moderateAnswers)
	p.hold(ana, holding.FixedIncome, 70_000, false)
	p.hold(ana, holding.ETF, 30_000, false)
	p.hold(ana, holding.MutualFund, 99_999, true)
	p.hold(bia, holding.Equity, 50_000, false)

	t.Run("should compare the active holdings of the investor to the reference allocation of the profile", func(t *testing.T) {
		got := must(p.measurer(assessedAt).Measure(t.Context(), ana))
		want := view.AllocationDrift{
			RiskProfile: "moderate", Currency: "BRL", Total: 100_000, LeftOutCurrencies: []string{},
			Classes: []view.ClassDrift{
				{Class: "fixed_income", Value: 70_000, CurrentShare: "0.70000000", TargetShare: "0.60000000", ShareDifference: "0.10000000", ValueDifference: 10_000},
				{Class: "funds", Value: 0, CurrentShare: "0.00000000", TargetShare: "0.20000000", ShareDifference: "-0.20000000", ValueDifference: -20_000},
				{Class: "variable_income", Value: 30_000, CurrentShare: "0.30000000", TargetShare: "0.20000000", ShareDifference: "0.10000000", ValueDifference: 10_000},
				{Class: "other", Value: 0, CurrentShare: "0.00000000", TargetShare: "0.00000000", ShareDifference: "0.00000000", ValueDifference: 0},
			},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Measure() mismatch (-want +got):\n%s", diff)
		}
	})

	refusals := []struct {
		name     string
		investor shared.InvestorID
		now      time.Time
		want     error
	}{
		{"should refuse to compare an investor who never answered the questionnaire", bia, assessedAt, profile.ErrNotAssessed},
		{"should refuse to compare against a profile that expired", ana, time.Date(2028, time.December, 11, 0, 0, 0, 0, time.UTC), profile.ErrExpired},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := p.measurer(tt.now).Measure(t.Context(), tt.investor); !errors.Is(err, tt.want) {
				t.Errorf("Measure() error = %v, want %v", err, tt.want)
			}
		})
	}
}
