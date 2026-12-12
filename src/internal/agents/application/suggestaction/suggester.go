// Package suggestaction is the use case of turning what an agent proposed
// about a fact into a suggestion to the user the fact concerns.
package suggestaction

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

type Suggester struct {
	suggestions suggestion.Repository
	unitOfWork  events.UnitOfWork
	policy      suggestion.AdvicePolicy
	now         func() time.Time
	newID       func() uuid.UUID
}

type Dependencies struct {
	Suggestions suggestion.Repository
	UnitOfWork  events.UnitOfWork
	Policy      suggestion.AdvicePolicy
	Now         func() time.Time
	NewID       func() uuid.UUID
}

func New(d Dependencies) *Suggester {
	return &Suggester{suggestions: d.Suggestions, unitOfWork: d.UnitOfWork, policy: d.Policy, now: d.Now, newID: d.NewID}
}

// Suggest stores the suggestion and its event. A repetition, the same event
// delivered again or the same action still awaiting an answer, creates
// nothing and is no error.
func (s *Suggester) Suggest(ctx context.Context, author agent.Agent, fact agent.Fact, proposal agent.Proposal) error {
	id, err := suggestion.NewID(s.newID())
	if err != nil {
		return err
	}
	suggested, err := author.Suggest(id, fact, proposal, s.policy, s.now())
	if err != nil {
		return err
	}
	err = s.unitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		if err := s.suggestions.Add(ctx, suggested); err != nil {
			return err
		}
		outbox.Record(suggested.RecordedEvents()...)
		return nil
	})
	if suggestion.IsRepetition(err) {
		return nil
	}
	return err
}
