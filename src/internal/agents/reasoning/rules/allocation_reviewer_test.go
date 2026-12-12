package rules_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/reasoning/rules"
)

type driftReader struct {
	allocation drift.Allocation
	err        error
	asked      []user.ID
}

func (r *driftReader) Measure(_ context.Context, investor user.ID) (drift.Allocation, error) {
	r.asked = append(r.asked, investor)
	return r.allocation, r.err
}

func classDrift(class drift.AssetClass, current, target, difference string) drift.ClassDrift {
	return drift.NewClassDrift(class, must(drift.ParseShare(current)), must(drift.ParseShare(target)), must(drift.ParseShare(difference)))
}

var (
	drifted = drift.NewAllocation(drift.Moderate,
		classDrift(drift.FixedIncome, "0.55000000", "0.60000000", "-0.05000000"),
		classDrift(drift.Funds, "0.45000000", "0.20000000", "0.25000000"),
		classDrift(drift.VariableIncome, "0", "0.20000000", "-0.20000000"),
		classDrift(drift.Other, "0", "0", "0"),
	)
	withinThreshold = drift.NewAllocation(drift.Moderate,
		classDrift(drift.FixedIncome, "0.50000000", "0.60000000", "-0.10000000"),
		classDrift(drift.Funds, "0.25000000", "0.20000000", "0.05000000"),
		classDrift(drift.VariableIncome, "0.25000000", "0.20000000", "0.05000000"),
		classDrift(drift.Other, "0", "0", "0"),
	)
	boldBelowInEquities = drift.NewAllocation(drift.Bold,
		classDrift(drift.FixedIncome, "0.66666667", "0.35000000", "0.31666667"),
		classDrift(drift.Funds, "0.33333333", "0.25000000", "0.08333333"),
		classDrift(drift.VariableIncome, "0", "0.40000000", "-0.40000000"),
		classDrift(drift.Other, "0", "0", "0"),
	)
)

const comparisonSentence = " A comparação da alocação mostra cada classe de ativo da sua carteira ao lado da referência do seu perfil."

var holdingNames = []string{"CDB Banco Mock", "Fundo Alpha Multimercado", "PETR4"}

func profileAssessed() agent.Fact {
	origin := must(suggestion.NewOrigin(uuid.New(), "InvestorProfileAssessed", recorded))
	return must(agent.NewFact(origin, ana, agent.NewData(map[string]string{"investor_id": ana.UUID().String(), "risk_profile": "moderate"})))
}

func TestAllocationReviewer(t *testing.T) {
	tests := []struct {
		name       string
		fact       agent.Fact
		allocation drift.Allocation
		err        error
		want       *shown
		wantErr    error
	}{
		{
			name:       "should propose to review the allocation when a class is more than the threshold away from the profile",
			fact:       positionRecorded(),
			allocation: drifted,
			want: &shown{
				Action: "review_allocation",
				Text:   "A sua carteira tem 45% em fundos e a referência do seu perfil moderado é 20%." + comparisonSentence,
				Points: [][2]string{
					{"Perfil", "moderado"},
					{"Fundos", "45% da carteira, referência de 20%"},
					{"Renda variável", "0% da carteira, referência de 20%"},
					{"Distância considerada", "mais de 10 pontos percentuais"},
				},
			},
		},
		{
			name:       "should name the farthest class and round the shares to two places when the profile was assessed",
			fact:       profileAssessed(),
			allocation: boldBelowInEquities,
			want: &shown{
				Action: "review_allocation",
				Text:   "A sua carteira tem 0% em renda variável e a referência do seu perfil arrojado é 40%." + comparisonSentence,
				Points: [][2]string{
					{"Perfil", "arrojado"},
					{"Renda fixa", "66,67% da carteira, referência de 35%"},
					{"Renda variável", "0% da carteira, referência de 40%"},
					{"Distância considerada", "mais de 10 pontos percentuais"},
				},
			},
		},
		{name: "should propose nothing when every class is within the threshold", fact: positionRecorded(), allocation: withinThreshold},
		{name: "should propose nothing and fail nothing without a profile", fact: positionRecorded(), err: fmt.Errorf("%w: sem perfil", drift.ErrNotMeasurable)},
		{name: "should propose nothing and fail nothing with an expired profile", fact: positionRecorded(), err: fmt.Errorf("%w: perfil vencido", drift.ErrNotMeasurable)},
		{name: "should propose nothing and fail nothing with an empty portfolio", fact: positionRecorded(), err: fmt.Errorf("%w: carteira vazia", drift.ErrNotMeasurable)},
		{name: "should fail when the drift cannot be read now", fact: positionRecorded(), err: errDriftDown, wantErr: errDriftDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			read := &driftReader{allocation: tt.allocation, err: tt.err}
			reviewer := rules.NewAllocationReviewer(read, drift.PercentagePoints(10))

			proposal, proposed, err := reviewer.Consider(t.Context(), tt.fact)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Consider() error = %v, want %v", err, tt.wantErr)
			}
			if proposed != (tt.want != nil) {
				t.Fatalf("Consider() proposed = %v, want %v", proposed, tt.want != nil)
			}
			if diff := cmp.Diff([]user.ID{ana}, read.asked, cmp.AllowUnexported(user.ID{})); diff != "" {
				t.Errorf("asked investors mismatch (-want +got):\n%s", diff)
			}
			if tt.want != nil {
				if diff := cmp.Diff(*tt.want, show(proposal)); diff != "" {
					t.Errorf("proposal mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
	t.Run("should speak only of asset classes and the profile, never of a holding nor of buying or selling", func(t *testing.T) {
		for _, allocation := range []drift.Allocation{drifted, boldBelowInEquities} {
			reviewer := rules.NewAllocationReviewer(&driftReader{allocation: allocation}, drift.PercentagePoints(10))

			proposal, _, err := reviewer.Consider(t.Context(), positionRecorded())
			if err != nil {
				t.Fatal(err)
			}

			everything := strings.ToLower(strings.Join(append(flatten(show(proposal).Points), show(proposal).Text), " | "))
			for _, forbidden := range append(lowered(holdingNames), "compre", "venda", "comprar", "vender", "rendimento futuro", "retorno esperado") {
				if strings.Contains(everything, forbidden) {
					t.Errorf("rationale %q mentions %q", everything, forbidden)
				}
			}
		}
	})
	t.Run("should take a lower threshold as a parameter", func(t *testing.T) {
		reviewer := rules.NewAllocationReviewer(&driftReader{allocation: withinThreshold}, drift.PercentagePoints(5))

		proposal, proposed, err := reviewer.Consider(t.Context(), positionRecorded())

		if err != nil || !proposed || show(proposal).Points[2] != [2]string{"Distância considerada", "mais de 5 pontos percentuais"} {
			t.Errorf("Consider() = %+v, %v, %v, want renda fixa beyond 5 points", show(proposal), proposed, err)
		}
	})
}

var errDriftDown = errors.New("drift down")

func flatten(points [][2]string) []string {
	flat := []string{}
	for _, point := range points {
		flat = append(flat, point[0], point[1])
	}
	return flat
}

func lowered(texts []string) []string {
	lower := []string{}
	for _, text := range texts {
		lower = append(lower, strings.ToLower(text))
	}
	return lower
}
