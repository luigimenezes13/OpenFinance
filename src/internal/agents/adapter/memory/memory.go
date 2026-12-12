// Package memory keeps the suggestions in memory, for the tests of the use
// cases. It refuses repetitions as the unique indexes of the table do.
package memory

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Suggestions struct {
	mutex    sync.Mutex
	mementos []suggestion.Memento
}

var _ suggestion.Repository = (*Suggestions)(nil)

func (r *Suggestions) Add(_ context.Context, s *suggestion.Suggestion) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	m := s.Memento()
	if slices.ContainsFunc(r.mementos, func(stored suggestion.Memento) bool { return sameOrigin(stored, m) }) {
		return suggestion.ErrAlreadySuggested
	}
	if slices.ContainsFunc(r.mementos, func(stored suggestion.Memento) bool { return sameOpenAction(stored, m) }) {
		return suggestion.ErrAwaitingAnswer
	}
	r.mementos = append(r.mementos, m)
	return nil
}

func sameOrigin(a, b suggestion.Memento) bool {
	return a.Agent == b.Agent && a.Origin.EventID() == b.Origin.EventID()
}

func sameOpenAction(a, b suggestion.Memento) bool {
	return a.Status == suggestion.StatusSuggested && a.Agent == b.Agent && a.Recipient == b.Recipient && a.Action == b.Action
}

func (r *Suggestions) ByID(_ context.Context, id suggestion.ID) (*suggestion.Suggestion, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	index := slices.IndexFunc(r.mementos, func(stored suggestion.Memento) bool { return stored.ID == id })
	if index < 0 {
		return nil, suggestion.ErrNotFound
	}
	return suggestion.FromMemento(r.mementos[index])
}

func (r *Suggestions) ByRecipient(_ context.Context, recipient user.ID) (suggestion.Suggestions, error) {
	found, err := r.matching(func(m suggestion.Memento) bool { return m.Recipient == recipient })
	slices.Reverse(found)
	return suggestion.NewSuggestions(found...), err
}

func (r *Suggestions) LapsedOn(_ context.Context, now time.Time) (suggestion.Suggestions, error) {
	found, err := r.matching(func(m suggestion.Memento) bool {
		return m.Status == suggestion.StatusSuggested && !now.Before(m.ExpiresAt)
	})
	return suggestion.NewSuggestions(found...), err
}

func (r *Suggestions) matching(matches func(suggestion.Memento) bool) ([]*suggestion.Suggestion, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	var found []*suggestion.Suggestion
	for _, stored := range r.mementos {
		found = appendMatching(found, stored, matches)
	}
	return found, nil
}

func appendMatching(found []*suggestion.Suggestion, stored suggestion.Memento, matches func(suggestion.Memento) bool) []*suggestion.Suggestion {
	if !matches(stored) {
		return found
	}
	loaded, _ := suggestion.FromMemento(stored)
	return append(found, loaded)
}

func (r *Suggestions) SaveAll(_ context.Context, suggestions suggestion.Suggestions) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	suggestions.Each(func(s *suggestion.Suggestion) {
		m := s.Memento()
		index := slices.IndexFunc(r.mementos, func(stored suggestion.Memento) bool { return stored.ID == m.ID })
		r.mementos[index] = m
	})
	return nil
}

// Count is how many suggestions are stored.
func (r *Suggestions) Count() int {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return len(r.mementos)
}

// UnitOfWork runs the change and keeps its events only when the change
// succeeds. It does not undo what the repository in memory wrote.
type UnitOfWork struct {
	mutex     sync.Mutex
	committed []events.Event
}

func (u *UnitOfWork) Run(ctx context.Context, change func(ctx context.Context, outbox events.Outbox) error) error {
	pending := &pendingEvents{}
	if err := change(ctx, pending); err != nil {
		return err
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.committed = append(u.committed, pending.recorded...)
	return nil
}

func (u *UnitOfWork) Names() []string {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	names := []string{}
	for _, e := range u.committed {
		names = append(names, e.Name())
	}
	return names
}

type pendingEvents struct {
	recorded []events.Event
}

func (p *pendingEvents) Record(recorded ...events.Event) {
	p.recorded = append(p.recorded, recorded...)
}
