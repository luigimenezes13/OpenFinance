package portfolio_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/portfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type driftMeasurer struct {
	measured view.AllocationDrift
	err      error
	investor shared.InvestorID
}

func (m *driftMeasurer) Measure(_ context.Context, investor shared.InvestorID) (view.AllocationDrift, error) {
	m.investor = investor
	return m.measured, m.err
}

type readClass struct {
	Class      string
	Current    string
	Target     string
	Difference string
}

func readClasses(allocation drift.Allocation) []readClass {
	got := []readClass{}
	allocation.Beyond(drift.PercentagePoints(0)).Each(func(c drift.ClassDrift) {
		got = append(got, readClass{c.Class().Code(), c.CurrentShare().Ratio().FloatString(8), c.TargetShare().Ratio().FloatString(8), c.Difference().Ratio().FloatString(8)})
	})
	return got
}

func TestAllocationDrift(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	ana, err := user.NewID(id)
	if err != nil {
		t.Fatal(err)
	}
	measured := view.AllocationDrift{
		RiskProfile: "moderate",
		Currency:    "BRL",
		Total:       100000,
		Classes: []view.ClassDrift{
			{Class: "fixed_income", Value: 55000, CurrentShare: "0.55000000", TargetShare: "0.60000000", ShareDifference: "-0.05000000", ValueDifference: -5000},
			{Class: "funds", Value: 45000, CurrentShare: "0.45000000", TargetShare: "0.20000000", ShareDifference: "0.25000000", ValueDifference: 25000},
			{Class: "variable_income", Value: 0, CurrentShare: "0.00000000", TargetShare: "0.20000000", ShareDifference: "-0.20000000", ValueDifference: -20000},
			{Class: "other", Value: 0, CurrentShare: "0.00000000", TargetShare: "0.00000000", ShareDifference: "0.00000000", ValueDifference: 0},
		},
	}

	t.Run("should ask Portfolio for the investor with the same id and read the profile and every class exactly", func(t *testing.T) {
		m := &driftMeasurer{measured: measured}

		got, err := portfolio.NewAllocationDrift(m).Measure(t.Context(), ana)

		if err != nil {
			t.Fatal(err)
		}
		if m.investor.UUID() != id || got.RiskProfile() != drift.Moderate {
			t.Errorf("asked %v and read %v, want %v and moderate", m.investor, got.RiskProfile(), id)
		}
		want := []readClass{
			{"fixed_income", "0.55000000", "0.60000000", "-0.05000000"},
			{"funds", "0.45000000", "0.20000000", "0.25000000"},
			{"variable_income", "0.00000000", "0.20000000", "-0.20000000"},
		}
		if diff := cmp.Diff(want, readClasses(got)); diff != "" {
			t.Errorf("classes mismatch (-want +got):\n%s", diff)
		}
	})
	empty := measured
	empty.Total = 0
	foreign := measured
	foreign.Total = 0
	foreign.LeftOutCurrencies = []string{"USD"}
	errDown := errors.New("database down")
	tests := []struct {
		name     string
		measured view.AllocationDrift
		err      error
		want     error
	}{
		{"should read an investor without a profile as not measurable", view.AllocationDrift{}, profile.ErrNotAssessed, drift.ErrNotMeasurable},
		{"should read an expired profile as not measurable", view.AllocationDrift{}, profile.ErrExpired, drift.ErrNotMeasurable},
		{"should read an empty portfolio as not measurable", empty, nil, drift.ErrNotMeasurable},
		{"should read a portfolio only in other currencies as not measurable", foreign, nil, drift.ErrNotMeasurable},
		{"should pass any other failure on", view.AllocationDrift{}, errDown, errDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := portfolio.NewAllocationDrift(&driftMeasurer{measured: tt.measured, err: tt.err}).Measure(t.Context(), ana)

			if !errors.Is(err, tt.want) {
				t.Errorf("Measure() error = %v, want %v", err, tt.want)
			}
		})
	}
	unknownClass := measured
	unknownClass.Classes = []view.ClassDrift{{Class: "crypto", CurrentShare: "1", TargetShare: "0", ShareDifference: "1"}}
	unknownProfile := measured
	unknownProfile.RiskProfile = "reckless"
	brokenShare := measured
	brokenShare.Classes = []view.ClassDrift{{Class: "funds", CurrentShare: "1e-1", TargetShare: "0", ShareDifference: "1"}}
	refused := []struct {
		name     string
		measured view.AllocationDrift
		want     error
	}{
		{"should refuse an asset class it does not know", unknownClass, drift.ErrAssetClass},
		{"should refuse a risk profile it does not know", unknownProfile, drift.ErrRiskProfile},
		{"should refuse a share that is not a decimal", brokenShare, drift.ErrShare},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			_, err := portfolio.NewAllocationDrift(&driftMeasurer{measured: tt.measured}).Measure(t.Context(), ana)

			if !errors.Is(err, tt.want) {
				t.Errorf("Measure() error = %v, want %v", err, tt.want)
			}
		})
	}
}
