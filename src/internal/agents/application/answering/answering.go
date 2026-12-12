// Package answering is what accepting and declining a suggestion share: load
// it locked, let the aggregate decide, store what changed and its events.
package answering

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Answer func(s *suggestion.Suggestion, by user.ID, now time.Time) error

type Dependencies struct {
	Suggestions suggestion.Repository
	UnitOfWork  events.UnitOfWork
	Now         func() time.Time
}

type Responder struct {
	dependencies Dependencies
	answer       Answer
}

func NewResponder(d Dependencies, answer Answer) *Responder {
	return &Responder{dependencies: d, answer: answer}
}

// Respond answers the suggestion on behalf of by. A refused answer still
// stores what the refusal changed: answering late expires the suggestion, and
// that expiry is committed before the refusal is returned.
func (r *Responder) Respond(ctx context.Context, id suggestion.ID, by user.ID) (view.Suggestion, error) {
	now := r.dependencies.Now()
	var refusal error
	var answered view.Suggestion
	err := r.dependencies.UnitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		found, err := r.dependencies.Suggestions.ByID(ctx, id)
		if err != nil {
			return err
		}
		refusal = r.answer(found, by, now)
		answered = view.Of(found, now)
		outbox.Record(found.RecordedEvents()...)
		return r.dependencies.Suggestions.SaveAll(ctx, suggestion.NewSuggestions(found))
	})
	if err != nil {
		return view.Suggestion{}, err
	}
	if refusal != nil {
		return view.Suggestion{}, refusal
	}
	return answered, nil
}
