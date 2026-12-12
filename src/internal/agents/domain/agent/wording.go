package agent

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// Wording writes again the text of a proposal that a rule already decided.
// Implementations may call a language model. They receive only the checked
// points, labels and values, never an id, a name, an institution or an amount
// of money, and what they return is not trusted until it passes the guard of
// suggestion.Rationale.Reworded.
type Wording interface {
	Word(ctx context.Context, author suggestion.AgentKey, action suggestion.Action, points suggestion.CheckedPoints) (string, error)
}

// Decorator wraps the reasoning of an agent, knowing whose it is and the
// nature of what it suggests.
type Decorator func(key suggestion.AgentKey, nature suggestion.Nature, reasoning Reasoning) Reasoning

// DecoratedBy is the same registration reasoning through what decorate makes
// of its reasoning.
func (a Agent) DecoratedBy(decorate Decorator) Agent {
	a.reasoning = decorate(a.key, a.nature, a.reasoning)
	return a
}

func (p Proposal) CheckedPoints() suggestion.CheckedPoints { return p.rationale.Points() }

// Reworded is the same action and checked points told by text, or the
// refusal of the guard.
func (p Proposal) Reworded(text string) (Proposal, error) {
	rationale, err := p.rationale.Reworded(text)
	if err != nil {
		return Proposal{}, err
	}
	return Propose(p.action, rationale), nil
}
