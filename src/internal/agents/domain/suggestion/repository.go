package suggestion

import (
	"context"
	"slices"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Repository interface {
	// Add stores a new suggestion. The agent having suggested from the same
	// origin event is ErrAlreadySuggested; the agent having the same action
	// waiting for an answer of the same recipient is ErrAwaitingAnswer.
	Add(ctx context.Context, s *Suggestion) error
	// ByID returns the suggestion, or ErrNotFound. Inside a transaction it
	// holds the suggestion until the end of it, so two answers never race.
	ByID(ctx context.Context, id ID) (*Suggestion, error)
	// ByRecipient returns the suggestions to the recipient, newest first.
	ByRecipient(ctx context.Context, recipient user.ID) (Suggestions, error)
	// LapsedOn returns the suggestions still waiting for an answer whose
	// validity passed at now, held like ByID.
	LapsedOn(ctx context.Context, now time.Time) (Suggestions, error)
	// SaveAll stores the status and the answer of each suggestion.
	SaveAll(ctx context.Context, suggestions Suggestions) error
}

// Suggestions is a list of suggestions, in the order the repository gave.
type Suggestions struct {
	items []*Suggestion
}

func NewSuggestions(items ...*Suggestion) Suggestions {
	return Suggestions{items: items}
}

func (s Suggestions) Each(visit func(*Suggestion)) {
	for _, item := range s.items {
		visit(item)
	}
}

func (s Suggestions) Count() int { return len(s.items) }

// InStatusOn keeps the suggestions whose status at now the filter admits.
func (s Suggestions) InStatusOn(filter StatusFilter, now time.Time) Suggestions {
	refused := func(item *Suggestion) bool { return !filter.admits(item.StatusOn(now)) }
	return Suggestions{items: slices.DeleteFunc(slices.Clone(s.items), refused)}
}

func (s Suggestions) ExpireOn(now time.Time) {
	s.Each(func(item *Suggestion) { item.Expire(now) })
}

func (s Suggestions) RecordedEvents() []events.Event {
	var recorded []events.Event
	s.Each(func(item *Suggestion) { recorded = append(recorded, item.RecordedEvents()...) })
	return recorded
}
