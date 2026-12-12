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

// agentNatures are the natures of the agents each value of
// ALLOCATION_SUGGESTION lets run. Off, the default, runs only the agents that
// organize what already happened. Advice agents need it on and, besides, an
// advice policy that allows them: only AdviceDisabled ships (Res. CVM 19).
var agentNatures = map[string]agent.Natures{
	"off": agent.AllowNatures(suggestion.Organization),
	"on":  agent.AllowNatures(suggestion.Organization, suggestion.InvestmentAdvice),
}

type agentsDependencies struct {
	db         *sql.DB
	measurer   *measureperformance.Measurer
	wiring     outboxWiring
	allocation string
	now        func() time.Time
}

func rosterFor(allocation string, candidates ...agent.Agent) agent.Roster {
	return agent.NewRoster(agentNatures[allocation], candidates...)
}

// newAgents subscribes the agents to the outbox and schedules the expiry of
// the suggestions, so call it before the queue starts.
func newAgents(d agentsDependencies) (*api.Suggestions, error) {
	catalog, err := rules.Catalog(agentsportfolio.NewPerformance(d.measurer))
	if err != nil {
		return nil, err
	}
	stored := agentspersistence.NewSuggestions(d.db)
	suggester := suggestaction.New(suggestaction.Dependencies{
		Suggestions: stored,
		UnitOfWork:  d.wiring.agents,
		Policy:      suggestion.AdviceDisabled{},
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
