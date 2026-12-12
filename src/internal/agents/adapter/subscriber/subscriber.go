// Package subscriber delivers the events of the outbox to the agents: it
// translates each envelope into a fact, asks every agent that reacts to it,
// and turns what they propose into suggestions.
package subscriber

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

var (
	ErrUnknownPayload = errors.New("agents: no translation for this event and payload version")
	ErrPayload        = errors.New("agents: payload cannot be read")
)

// Name is the subscriber name every delivery to the agents is queued under.
const Name = "agents"

type Suggester interface {
	Suggest(ctx context.Context, author agent.Agent, fact agent.Fact, proposal agent.Proposal) error
}

type payloadKey struct {
	name    string
	version int
}

// translations knows, per event and payload version, the field that names
// the user the event concerns. A new event or version is a new entry.
var translations = map[payloadKey]string{
	{name: "PositionRecorded", version: 1}:        "investor_id",
	{name: "InvestorProfileAssessed", version: 1}: "investor_id",
}

// New subscribes the roster to every event some agent of it reacts to.
// Delivery is at least once: a repeated envelope makes the same suggestion,
// which the suggester ignores.
func New(roster agent.Roster, suggester Suggester) outbox.Subscriber {
	return outbox.Subscriber{
		Name:   Name,
		Events: roster.EventNames(),
		Receive: func(ctx context.Context, envelope outbox.Envelope) error {
			fact, err := factOf(envelope)
			if err != nil {
				return err
			}
			return roster.ReactingTo(fact.EventName()).Each(func(reacting agent.Agent) error {
				return consider(ctx, reacting, fact, suggester)
			})
		},
	}
}

func consider(ctx context.Context, reacting agent.Agent, fact agent.Fact, suggester Suggester) error {
	proposal, proposed, err := reacting.Consider(ctx, fact)
	if err != nil || !proposed {
		return err
	}
	return suggester.Suggest(ctx, reacting, fact, proposal)
}

func factOf(envelope outbox.Envelope) (agent.Fact, error) {
	recipientField, known := translations[payloadKey{name: envelope.Name, version: envelope.Version}]
	if !known {
		return agent.Fact{}, fmt.Errorf("%w: %s v%d", ErrUnknownPayload, envelope.Name, envelope.Version)
	}
	var values map[string]string
	if err := json.Unmarshal(envelope.Payload, &values); err != nil {
		return agent.Fact{}, fmt.Errorf("%w: %s v%d: %w", ErrPayload, envelope.Name, envelope.Version, err)
	}
	recipient, err := recipientOf(values[recipientField])
	if err != nil {
		return agent.Fact{}, fmt.Errorf("%w: %s v%d: %w", ErrPayload, envelope.Name, envelope.Version, err)
	}
	origin, err := suggestion.NewOrigin(envelope.ID, envelope.Name, envelope.OccurredAt)
	if err != nil {
		return agent.Fact{}, err
	}
	return agent.NewFact(origin, recipient, agent.NewData(values))
}

func recipientOf(text string) (user.ID, error) {
	id, err := uuid.Parse(text)
	if err != nil {
		return user.ID{}, err
	}
	return user.NewID(id)
}
