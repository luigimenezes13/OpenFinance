// Package agent is the registration of the agents: which events each one
// reacts to, the nature of what it suggests, and how it reasons. An agent is
// a registration: a new agent changes no rule of the domain.
package agent

import (
	"context"
	"slices"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// Reasoning considers a fact and proposes an action, or nothing. An
// implementation may be a rule or, later, a language model behind the same
// port. It never answers, applies nor executes anything: it only proposes,
// and the user decides.
type Reasoning interface {
	Consider(ctx context.Context, fact Fact) (Proposal, bool, error)
}

// Proposal is the action a reasoning proposes and why.
type Proposal struct {
	action    suggestion.Action
	rationale suggestion.Rationale
}

func Propose(action suggestion.Action, rationale suggestion.Rationale) Proposal {
	return Proposal{action: action, rationale: rationale}
}

func (p Proposal) Action() suggestion.Action { return p.action }

func (p Proposal) Rationale() suggestion.Rationale { return p.rationale }

// Agent is the registration of one agent.
type Agent struct {
	key       suggestion.AgentKey
	reactsTo  []string
	nature    suggestion.Nature
	validity  suggestion.Validity
	reasoning Reasoning
}

// New registers an agent whose suggestions last the default validity.
func New(key suggestion.AgentKey, nature suggestion.Nature, reasoning Reasoning, reactsTo ...string) Agent {
	return Agent{key: key, reactsTo: slices.Clone(reactsTo), nature: nature, validity: suggestion.DefaultValidity(), reasoning: reasoning}
}

// ValidFor is the same agent with suggestions that last validity.
func (a Agent) ValidFor(validity suggestion.Validity) Agent {
	a.validity = validity
	return a
}

func (a Agent) Key() suggestion.AgentKey { return a.key }

func (a Agent) ReactsTo(eventName string) bool { return slices.Contains(a.reactsTo, eventName) }

func (a Agent) Consider(ctx context.Context, fact Fact) (Proposal, bool, error) {
	return a.reasoning.Consider(ctx, fact)
}

// Suggest makes the proposal a suggestion to the user the fact concerns,
// with the nature and the validity of this registration.
func (a Agent) Suggest(id suggestion.ID, fact Fact, proposal Proposal, policy suggestion.AdvicePolicy, now time.Time) (*suggestion.Suggestion, error) {
	return suggestion.Suggest(id, fact.Concerning(), a.key, a.nature, fact.Origin(), proposal.action, proposal.rationale, a.validity, policy, now)
}

func (a Agent) isOf(allowed Natures) bool { return allowed.includes(a.nature) }
