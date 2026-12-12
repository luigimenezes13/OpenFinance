package rules

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// AllocationReviewer proposes reviewing the allocation when some asset class
// of the portfolio is farther than the threshold from the reference share of
// the risk profile of the investor. Saying how to allocate is investment
// advice (Res. CVM 19), so it is registered as such. Its text names only
// asset classes and the profile: never a holding or a product, never buying
// or selling, never a return to come.
type AllocationReviewer struct {
	reader    drift.Reader
	threshold drift.Share
}

func NewAllocationReviewer(reader drift.Reader, threshold drift.Share) AllocationReviewer {
	return AllocationReviewer{reader: reader, threshold: threshold}
}

// Consider proposes nothing, and fails nothing, when the drift cannot be
// measured: no profile, an expired one, or an empty portfolio. Any other
// failure to read is returned, so the fact is considered again later.
func (r AllocationReviewer) Consider(ctx context.Context, fact agent.Fact) (agent.Proposal, bool, error) {
	allocation, err := r.reader.Measure(ctx, fact.Concerning())
	if errors.Is(err, drift.ErrNotMeasurable) {
		return agent.Proposal{}, false, nil
	}
	if err != nil {
		return agent.Proposal{}, false, err
	}
	beyond := allocation.Beyond(r.threshold)
	if beyond.IsEmpty() {
		return agent.Proposal{}, false, nil
	}
	return r.proposalFor(allocation.RiskProfile(), beyond)
}

func (r AllocationReviewer) proposalFor(riskProfile drift.RiskProfile, beyond drift.Classes) (agent.Proposal, bool, error) {
	profileName := riskProfileNames[riskProfile]
	farthest := beyond.Farthest()
	text := fmt.Sprintf("A sua carteira tem %s em %s e a referência do seu perfil %s é %s. "+
		"A comparação da alocação mostra cada classe de ativo da sua carteira ao lado da referência do seu perfil.",
		shareText(farthest.CurrentShare()), assetClassNames[farthest.Class()].inText, profileName, shareText(farthest.TargetShare()))
	labelled := [][2]string{{"Perfil", profileName}}
	beyond.Each(func(class drift.ClassDrift) { labelled = append(labelled, classPoint(class)) })
	labelled = append(labelled, [2]string{"Distância considerada", "mais de " + pointsText(r.threshold) + " pontos percentuais"})
	rationale, err := rationaleOf(text, labelled...)
	if err != nil {
		return agent.Proposal{}, false, err
	}
	return agent.Propose(suggestion.ReviewAllocation, rationale), true, nil
}

func classPoint(class drift.ClassDrift) [2]string {
	value := fmt.Sprintf("%s da carteira, referência de %s", shareText(class.CurrentShare()), shareText(class.TargetShare()))
	return [2]string{assetClassNames[class.Class()].label, value}
}

type assetClassName struct {
	label  string
	inText string
}

var assetClassNames = map[drift.AssetClass]assetClassName{
	drift.FixedIncome:    {label: "Renda fixa", inText: "renda fixa"},
	drift.Funds:          {label: "Fundos", inText: "fundos"},
	drift.VariableIncome: {label: "Renda variável", inText: "renda variável"},
	drift.Other:          {label: "Outros", inText: "outros"},
}

var riskProfileNames = map[drift.RiskProfile]string{
	drift.Conservative: "conservador",
	drift.Moderate:     "moderado",
	drift.Bold:         "arrojado",
}

// shareText writes the share as a Brazilian percentage with up to two
// places, rounding halves away from zero, computed exactly.
func shareText(share drift.Share) string {
	return pointsText(share) + "%"
}

func pointsText(share drift.Share) string {
	scaled := new(big.Rat).Mul(share.Ratio(), hundred).FloatString(2)
	whole := strings.TrimSuffix(strings.TrimRight(scaled, "0"), ".")
	return strings.Replace(whole, ".", ",", 1)
}
