package main

import (
	"database/sql"
	"time"

	"github.com/google/uuid"

	agentspersistence "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/persistence"
	agentsportfolio "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/portfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/subscriber"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/acceptsuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/answering"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/declinesuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/expiresuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/listsuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/suggestaction"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/reasoning/rules"
	"github.com/luigimenezes13/OpenFinance/src/internal/api"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
)

const (
	expiryTask     = "agents.expire_suggestions"
	expiryInterval = time.Hour
)

// agentAllowance is what one value of ALLOCATION_SUGGESTION lets the agents
// do: the natures of the agents that run and the policy the aggregate asks
// before a suggestion of investment advice. Both locks open together.
type agentAllowance struct {
	natures agent.Natures
	policy  suggestion.AdvicePolicy
}

// agentAllowances follow ALLOCATION_SUGGESTION. Off, the default, runs only
// the agents that organize what already happened, and the aggregate refuses
// advice. On is for the operator alone: advising anyone else depends on a
// legal opinion (Res. CVM 19).
var agentAllowances = map[string]agentAllowance{
	"off": {natures: agent.AllowNatures(suggestion.Organization), policy: suggestion.AdviceDisabled{}},
	"on":  {natures: agent.AllowNatures(suggestion.Organization, suggestion.InvestmentAdvice), policy: suggestion.AdviceToOperator{}},
}

type agentsDependencies struct {
	db         *sql.DB
	measurer   *measureperformance.Measurer
	drift      agentsportfolio.DriftMeasurer
	wiring     outboxWiring
	allocation string
	now        func() time.Time
}

func rosterFor(allocation string, candidates ...agent.Agent) agent.Roster {
	return agent.NewRoster(agentAllowances[allocation].natures, candidates...)
}

func advicePolicyFor(allocation string) suggestion.AdvicePolicy {
	return agentAllowances[allocation].policy
}

// newAgents subscribes the agents to the outbox and schedules the expiry of
// the suggestions, so call it before the queue starts.
func newAgents(d agentsDependencies) (*api.Suggestions, error) {
	catalog, err := rules.Catalog(agentsportfolio.NewPerformance(d.measurer), agentsportfolio.NewAllocationDrift(d.drift))
	if err != nil {
		return nil, err
	}
	stored := agentspersistence.NewSuggestions(d.db)
	suggester := suggestaction.New(suggestaction.Dependencies{
		Suggestions: stored,
		UnitOfWork:  d.wiring.agents,
		Policy:      advicePolicyFor(d.allocation),
		Now:         d.now,
		NewID:       uuid.New,
	})
	if err := d.wiring.subscriptions.Subscribe(subscriber.New(rosterFor(d.allocation, catalog...), suggester)); err != nil {
		return nil, err
	}
	expirer := expiresuggestions.New(expiresuggestions.Dependencies{Suggestions: stored, UnitOfWork: d.wiring.agents, Now: d.now})
	if err := d.wiring.queue.Every(expiryTask, expiryInterval, expirer.Expire); err != nil {
		return nil, err
	}
	answers := answering.Dependencies{Suggestions: stored, UnitOfWork: d.wiring.agents, Now: d.now}
	return &api.Suggestions{
		Lister:   listsuggestions.New(listsuggestions.Dependencies{Suggestions: stored, Now: d.now}),
		Acceptor: acceptsuggestion.New(answers),
		Decliner: declinesuggestion.New(answers),
	}, nil
}
