package persistence_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	suggestedAt = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	expiresAt   = suggestedAt.Add(7 * 24 * time.Hour)
	watcher     = must(suggestion.NewAgentKey("benchmark-watcher"))
	keeper      = must(suggestion.NewAgentKey("connection-keeper"))
)

type store struct {
	db          *sql.DB
	suggestions *persistence.Suggestions
}

func newStore(t *testing.T) store {
	t.Helper()
	db := postgrestest.New(t)
	return store{db: db, suggestions: persistence.NewSuggestions(db)}
}

func (s store) count(t *testing.T, query string) int {
	t.Helper()
	var total int
	if err := s.db.QueryRowContext(t.Context(), query).Scan(&total); err != nil {
		t.Fatalf("count: %v", err)
	}
	return total
}

func newUser() user.ID { return must(user.NewID(uuid.New())) }

func suggest(recipient user.ID, agent suggestion.AgentKey, eventID uuid.UUID, at time.Time) *suggestion.Suggestion {
	origin := must(suggestion.NewOrigin(eventID, "PositionRecorded", at.Add(-time.Hour)))
	rationale := must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
		must(suggestion.NewCheckedPoint("Janela", "2026-11-11 a 2026-12-11")),
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%")),
	))
	s := must(suggestion.Suggest(must(suggestion.NewID(uuid.New())), recipient, agent, suggestion.Organization, origin,
		suggestion.ReviewPerformanceReport, rationale, suggestion.DefaultValidity(), suggestion.AdviceDisabled{}, at))
	s.RecordedEvents()
	return s
}

func (s store) add(t *testing.T, added *suggestion.Suggestion) {
	t.Helper()
	if err := s.suggestions.Add(t.Context(), added); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
}

var mementoTypes = cmp.AllowUnexported(
	suggestion.ID{}, user.ID{}, suggestion.AgentKey{}, suggestion.Nature{}, suggestion.Origin{}, suggestion.Action{},
	suggestion.Rationale{}, suggestion.CheckedPoints{}, suggestion.CheckedPoint{}, suggestion.Status{}, suggestion.Answer{},
)

func TestSuggestions(t *testing.T) {
	t.Run("should load what it stored", func(t *testing.T) {
		s := newStore(t)
		stored := suggest(newUser(), watcher, uuid.New(), suggestedAt)
		s.add(t, stored)

		got := must(s.suggestions.ByID(t.Context(), stored.ID()))

		if diff := cmp.Diff(stored.Memento(), got.Memento(), mementoTypes); diff != "" {
			t.Errorf("ByID() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should not find a suggestion that does not exist", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.suggestions.ByID(t.Context(), must(suggestion.NewID(uuid.New()))); !errors.Is(err, suggestion.ErrNotFound) {
			t.Errorf("ByID() error = %v, want %v", err, suggestion.ErrNotFound)
		}
	})
	t.Run("should refuse a second suggestion of the agent from the same event", func(t *testing.T) {
		s := newStore(t)
		ana, eventID := newUser(), uuid.New()
		first := suggest(ana, watcher, eventID, suggestedAt)
		s.add(t, first)
		must(struct{}{}, first.Accept(ana, suggestedAt.Add(time.Hour)))
		must(struct{}{}, s.suggestions.SaveAll(t.Context(), suggestion.NewSuggestions(first)))

		err := s.suggestions.Add(t.Context(), suggest(ana, watcher, eventID, suggestedAt))

		if !errors.Is(err, suggestion.ErrAlreadySuggested) {
			t.Errorf("Add() error = %v, want %v", err, suggestion.ErrAlreadySuggested)
		}
	})
	t.Run("should let another agent suggest from the same event", func(t *testing.T) {
		s := newStore(t)
		ana, eventID := newUser(), uuid.New()
		s.add(t, suggest(ana, watcher, eventID, suggestedAt))

		if err := s.suggestions.Add(t.Context(), suggest(ana, keeper, eventID, suggestedAt)); err != nil {
			t.Errorf("Add() error = %v, want nil", err)
		}
	})
	t.Run("should refuse the same action to the same recipient while one awaits an answer", func(t *testing.T) {
		s := newStore(t)
		ana := newUser()
		s.add(t, suggest(ana, watcher, uuid.New(), suggestedAt))

		err := s.suggestions.Add(t.Context(), suggest(ana, watcher, uuid.New(), suggestedAt))

		if !errors.Is(err, suggestion.ErrAwaitingAnswer) {
			t.Errorf("Add() error = %v, want %v", err, suggestion.ErrAwaitingAnswer)
		}
	})
	for _, closing := range []struct {
		name  string
		close func(s *suggestion.Suggestion, recipient user.ID)
	}{
		{"accepted", func(s *suggestion.Suggestion, recipient user.ID) { s.Accept(recipient, suggestedAt.Add(time.Hour)) }},
		{"declined", func(s *suggestion.Suggestion, recipient user.ID) { s.Decline(recipient, suggestedAt.Add(time.Hour)) }},
		{"expired", func(s *suggestion.Suggestion, _ user.ID) { s.Expire(expiresAt) }},
	} {
		t.Run("should suggest the same action again once the last one was "+closing.name, func(t *testing.T) {
			s := newStore(t)
			ana := newUser()
			first := suggest(ana, watcher, uuid.New(), suggestedAt)
			s.add(t, first)
			closing.close(first, ana)
			must(struct{}{}, s.suggestions.SaveAll(t.Context(), suggestion.NewSuggestions(first)))

			if err := s.suggestions.Add(t.Context(), suggest(ana, watcher, uuid.New(), expiresAt)); err != nil {
				t.Errorf("Add() error = %v, want nil", err)
			}
		})
	}
	t.Run("should save the answer and the status", func(t *testing.T) {
		s := newStore(t)
		ana := newUser()
		stored := suggest(ana, watcher, uuid.New(), suggestedAt)
		s.add(t, stored)
		must(struct{}{}, stored.Decline(ana, suggestedAt.Add(time.Hour)))

		must(struct{}{}, s.suggestions.SaveAll(t.Context(), suggestion.NewSuggestions(stored)))

		got := must(s.suggestions.ByID(t.Context(), stored.ID()))
		if diff := cmp.Diff(stored.Memento(), got.Memento(), mementoTypes); diff != "" {
			t.Errorf("ByID() after SaveAll mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should list the suggestions of the recipient newest first", func(t *testing.T) {
		s := newStore(t)
		ana, bia := newUser(), newUser()
		older := suggest(ana, watcher, uuid.New(), suggestedAt)
		newer := suggest(ana, keeper, uuid.New(), suggestedAt.Add(time.Hour))
		s.add(t, older)
		s.add(t, newer)
		s.add(t, suggest(bia, watcher, uuid.New(), suggestedAt))

		listed := must(s.suggestions.ByRecipient(t.Context(), ana))

		if diff := cmp.Diff([]suggestion.ID{newer.ID(), older.ID()}, ids(listed), mementoTypes); diff != "" {
			t.Errorf("ByRecipient() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should find only the unanswered suggestions past their validity", func(t *testing.T) {
		s := newStore(t)
		ana := newUser()
		lapsed := suggest(ana, watcher, uuid.New(), suggestedAt)
		answered := suggest(ana, keeper, uuid.New(), suggestedAt)
		recent := suggest(newUser(), watcher, uuid.New(), suggestedAt.Add(time.Hour))
		for _, added := range []*suggestion.Suggestion{lapsed, answered, recent} {
			s.add(t, added)
		}
		must(struct{}{}, answered.Accept(ana, suggestedAt.Add(time.Hour)))
		must(struct{}{}, s.suggestions.SaveAll(t.Context(), suggestion.NewSuggestions(answered)))

		got := must(s.suggestions.LapsedOn(t.Context(), expiresAt))

		if diff := cmp.Diff([]suggestion.ID{lapsed.ID()}, ids(got), mementoTypes); diff != "" {
			t.Errorf("LapsedOn() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should refuse a status the domain does not have", func(t *testing.T) {
		s := newStore(t)
		stored := suggest(newUser(), watcher, uuid.New(), suggestedAt)
		s.add(t, stored)

		_, err := s.db.ExecContext(t.Context(), `UPDATE agent_suggestions SET status = 'executed' WHERE id = $1`, stored.ID().UUID())

		if err == nil {
			t.Error("UPDATE status = executed succeeded, want the check to refuse it")
		}
	})
}

func ids(listed suggestion.Suggestions) []suggestion.ID {
	var got []suggestion.ID
	listed.Each(func(s *suggestion.Suggestion) { got = append(got, s.ID()) })
	return got
}

func queueWriter(t *testing.T, db *sql.DB) *outbox.Writer {
	t.Helper()
	mappers := must(outbox.NewMappers(eventmapper.All()...))
	subscriptions := must(outbox.NewSubscriptions(outbox.NewDomainEventLog(slog.New(slog.DiscardHandler), mappers.EventNames()...)))
	queue := must(outbox.NewQueue(db, subscriptions, outbox.DefaultConfig(slog.New(slog.DiscardHandler))))
	return queue.Writer(mappers)
}

var errChangeFailed = errors.New("change failed")

func TestUnitOfWork(t *testing.T) {
	add := func(s store, added *suggestion.Suggestion, after error) func(ctx context.Context, outbox events.Outbox) error {
		return func(ctx context.Context, outbox events.Outbox) error {
			if err := s.suggestions.Add(ctx, added); err != nil {
				return err
			}
			outbox.Record(added.RecordedEvents()...)
			return after
		}
	}
	fresh := func() *suggestion.Suggestion {
		origin := must(suggestion.NewOrigin(uuid.New(), "PositionRecorded", suggestedAt))
		rationale := must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."))
		return must(suggestion.Suggest(must(suggestion.NewID(uuid.New())), newUser(), watcher, suggestion.Organization, origin,
			suggestion.ReviewPerformanceReport, rationale, suggestion.DefaultValidity(), suggestion.AdviceDisabled{}, suggestedAt))
	}
	t.Run("should store the suggestion and its event in one transaction", func(t *testing.T) {
		s := newStore(t)
		unitOfWork := persistence.NewUnitOfWork(s.db, queueWriter(t, s.db))

		if err := unitOfWork.Run(t.Context(), add(s, fresh(), nil)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}

		if got := s.count(t, `SELECT count(*) FROM agent_suggestions`); got != 1 {
			t.Errorf("suggestions = %d, want 1", got)
		}
		if got := s.count(t, `SELECT count(*) FROM outbox_events WHERE name = 'ActionSuggested' AND version = 1`); got != 1 {
			t.Errorf("stored events = %d, want 1", got)
		}
	})
	t.Run("should store neither when the change fails", func(t *testing.T) {
		s := newStore(t)
		unitOfWork := persistence.NewUnitOfWork(s.db, queueWriter(t, s.db))

		err := unitOfWork.Run(t.Context(), add(s, fresh(), errChangeFailed))

		if !errors.Is(err, errChangeFailed) || s.count(t, `SELECT count(*) FROM agent_suggestions`) != 0 || s.count(t, `SELECT count(*) FROM outbox_events`) != 0 {
			t.Errorf("Run() error = %v, want %v and nothing stored", err, errChangeFailed)
		}
	})
}
