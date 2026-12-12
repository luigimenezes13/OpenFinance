package suggestion_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

func TestSuggest(t *testing.T) {
	t.Run("should create a suggestion waiting for an answer until its validity ends", func(t *testing.T) {
		s := must(suggest(suggestion.Organization, suggestion.AdviceDisabled{}))

		m := s.Memento()
		if m.Status != suggestion.StatusSuggested || !m.SuggestedAt.Equal(suggestedAt) || !m.ExpiresAt.Equal(expiresAt) || m.Answer.IsGiven() {
			t.Errorf("Memento() = %+v, want suggested until %v without an answer", m, expiresAt)
		}
	})
	t.Run("should record that an action was suggested", func(t *testing.T) {
		s := must(suggest(suggestion.Organization, suggestion.AdviceDisabled{}))

		recorded := s.RecordedEvents()

		if diff := cmp.Diff([]string{"ActionSuggested"}, eventNames(recorded)); diff != "" {
			t.Fatalf("RecordedEvents() mismatch (-want +got):\n%s", diff)
		}
		event := recorded[0].(suggestion.ActionSuggested)
		if event.Suggestion() != suggestion1 || event.Recipient() != ana || event.Agent() != watcher || event.Action() != suggestion.ReviewPerformanceReport ||
			event.Nature() != suggestion.Organization || event.Origin() != origin || !event.OccurredAt().Equal(suggestedAt) {
			t.Errorf("ActionSuggested = %+v, want the suggestion of ana by the watcher", event)
		}
	})
	t.Run("should refuse investment advice while advice is disabled", func(t *testing.T) {
		if _, err := suggest(suggestion.InvestmentAdvice, suggestion.AdviceDisabled{}); !errors.Is(err, suggestion.ErrAdviceDisabled) {
			t.Errorf("Suggest(advice) error = %v, want %v", err, suggestion.ErrAdviceDisabled)
		}
	})
	t.Run("should ask the policy before suggesting investment advice", func(t *testing.T) {
		if _, err := suggest(suggestion.InvestmentAdvice, suggestion.AdviceToOperator{}); err != nil {
			t.Errorf("Suggest(advice) error = %v, want nil with a policy that allows it", err)
		}
	})
	t.Run("should always allow organization", func(t *testing.T) {
		for _, policy := range []suggestion.AdvicePolicy{suggestion.AdviceDisabled{}, suggestion.AdviceToOperator{}} {
			if _, err := suggest(suggestion.Organization, policy); err != nil {
				t.Errorf("Suggest(organization, %T) error = %v, want nil", policy, err)
			}
		}
	})

	incomplete := []struct {
		name    string
		suggest func() error
		want    error
	}{
		{"should refuse a suggestion without an id", func() error {
			_, err := suggestion.Suggest(suggestion.ID{}, ana, watcher, suggestion.Organization, origin, suggestion.ReviewPerformanceReport, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrIdentity},
		{"should refuse a suggestion without a recipient", func() error {
			_, err := suggestion.Suggest(suggestion1, user.ID{}, watcher, suggestion.Organization, origin, suggestion.ReviewPerformanceReport, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrIdentity},
		{"should refuse a suggestion without an agent", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, suggestion.AgentKey{}, suggestion.Organization, origin, suggestion.ReviewPerformanceReport, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrAgentKey},
		{"should refuse a suggestion without a nature", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, watcher, suggestion.Nature{}, origin, suggestion.ReviewPerformanceReport, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrNature},
		{"should refuse a suggestion without an origin", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, watcher, suggestion.Organization, suggestion.Origin{}, suggestion.ReviewPerformanceReport, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrOrigin},
		{"should refuse a suggestion without an action", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, watcher, suggestion.Organization, origin, suggestion.Action{}, rationale, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrAction},
		{"should refuse a suggestion without a rationale", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, watcher, suggestion.Organization, origin, suggestion.ReviewPerformanceReport, suggestion.Rationale{}, week, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrRationale},
		{"should refuse a suggestion without a validity", func() error {
			_, err := suggestion.Suggest(suggestion1, ana, watcher, suggestion.Organization, origin, suggestion.ReviewPerformanceReport, rationale, suggestion.Validity{}, suggestion.AdviceDisabled{}, suggestedAt)
			return err
		}, suggestion.ErrValidity},
	}
	for _, tt := range incomplete {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.suggest(); !errors.Is(err, tt.want) {
				t.Errorf("Suggest() error = %v, want %v", err, tt.want)
			}
		})
	}
}

type answer func(s *suggestion.Suggestion, by user.ID, now time.Time) error

var (
	accept  answer = (*suggestion.Suggestion).Accept
	decline answer = (*suggestion.Suggestion).Decline
)

func TestAnswer(t *testing.T) {
	answers := []struct {
		name   string
		answer answer
		status suggestion.Status
		event  string
	}{
		{"accept", accept, suggestion.StatusAccepted, "SuggestionAccepted"},
		{"decline", decline, suggestion.StatusDeclined, "SuggestionDeclined"},
	}
	for _, a := range answers {
		t.Run("should "+a.name+" and record who answered and when", func(t *testing.T) {
			s := suggested()
			answeredAt := suggestedAt.Add(time.Hour)

			if err := a.answer(s, ana, answeredAt); err != nil {
				t.Fatalf("%s() error = %v", a.name, err)
			}

			m := s.Memento()
			if m.Status != a.status || m.Answer.By() != ana || !m.Answer.At().Equal(answeredAt) {
				t.Errorf("Memento() = %+v, want %v by ana at %v", m, a.status, answeredAt)
			}
			if diff := cmp.Diff([]string{a.event}, eventNames(s.RecordedEvents())); diff != "" {
				t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
			}
		})
		t.Run("should let only the recipient "+a.name, func(t *testing.T) {
			s := suggested()

			err := a.answer(s, bia, suggestedAt.Add(time.Hour))

			if !errors.Is(err, suggestion.ErrNotRecipient) || s.Memento().Status != suggestion.StatusSuggested || len(s.RecordedEvents()) != 0 {
				t.Errorf("%s(bia) error = %v, status %v, want %v and nothing changed", a.name, err, s.Memento().Status, suggestion.ErrNotRecipient)
			}
		})
		for _, first := range answers {
			t.Run("should refuse to "+a.name+" what was already answered with "+first.name, func(t *testing.T) {
				s := suggested()
				must(struct{}{}, first.answer(s, ana, suggestedAt.Add(time.Hour)))
				s.RecordedEvents()

				err := a.answer(s, ana, suggestedAt.Add(2*time.Hour))

				if !errors.Is(err, suggestion.ErrAlreadyAnswered) || s.Memento().Status != first.status || len(s.RecordedEvents()) != 0 {
					t.Errorf("%s() again error = %v, status %v, want %v and the first answer kept", a.name, err, s.Memento().Status, suggestion.ErrAlreadyAnswered)
				}
			})
		}
		t.Run("should refuse to "+a.name+" after the validity and expire the suggestion instead", func(t *testing.T) {
			s := suggested()

			err := a.answer(s, ana, expiresAt)

			m := s.Memento()
			if !errors.Is(err, suggestion.ErrExpired) || m.Status != suggestion.StatusExpired || m.Answer.IsGiven() {
				t.Errorf("%s() late error = %v, memento %+v, want %v, expired and unanswered", a.name, err, m, suggestion.ErrExpired)
			}
			if diff := cmp.Diff([]string{"SuggestionExpired"}, eventNames(s.RecordedEvents())); diff != "" {
				t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
			}
		})
		t.Run("should refuse to "+a.name+" a suggestion that expired", func(t *testing.T) {
			s := suggested()
			s.Expire(expiresAt)
			s.RecordedEvents()

			err := a.answer(s, ana, expiresAt.Add(time.Hour))

			if !errors.Is(err, suggestion.ErrExpired) || s.Memento().Status != suggestion.StatusExpired || len(s.RecordedEvents()) != 0 {
				t.Errorf("%s() expired error = %v, want %v and nothing recorded", a.name, err, suggestion.ErrExpired)
			}
		})
	}
}

func TestExpire(t *testing.T) {
	t.Run("should expire an unanswered suggestion once its validity passed", func(t *testing.T) {
		s := suggested()

		s.Expire(expiresAt)

		recorded := s.RecordedEvents()
		if s.Memento().Status != suggestion.StatusExpired || len(recorded) != 1 {
			t.Fatalf("Expire() left %v with %v, want expired with one event", s.Memento().Status, eventNames(recorded))
		}
		event := recorded[0].(suggestion.SuggestionExpired)
		if event.Name() != "SuggestionExpired" || event.Suggestion() != suggestion1 || !event.OccurredAt().Equal(expiresAt) {
			t.Errorf("SuggestionExpired = %+v, want the suggestion at the end of its validity", event)
		}
	})
	t.Run("should do nothing while the validity lasts", func(t *testing.T) {
		s := suggested()

		s.Expire(expiresAt.Add(-time.Nanosecond))

		if s.Memento().Status != suggestion.StatusSuggested || len(s.RecordedEvents()) != 0 {
			t.Errorf("Expire() early left %v, want suggested and nothing recorded", s.Memento().Status)
		}
	})
	for _, a := range []struct {
		name   string
		answer answer
		status suggestion.Status
	}{{"accepted", accept, suggestion.StatusAccepted}, {"declined", decline, suggestion.StatusDeclined}} {
		t.Run("should never expire a suggestion that was "+a.name, func(t *testing.T) {
			s := suggested()
			must(struct{}{}, a.answer(s, ana, suggestedAt.Add(time.Hour)))
			s.RecordedEvents()

			s.Expire(expiresAt.Add(time.Hour))

			if s.Memento().Status != a.status || len(s.RecordedEvents()) != 0 {
				t.Errorf("Expire() changed a %s suggestion to %v", a.name, s.Memento().Status)
			}
		})
	}
	t.Run("should expire only once", func(t *testing.T) {
		s := suggested()
		s.Expire(expiresAt)
		s.RecordedEvents()

		s.Expire(expiresAt.Add(time.Hour))

		if got := s.RecordedEvents(); len(got) != 0 {
			t.Errorf("second Expire() recorded %v, want nothing", eventNames(got))
		}
	})
}

func TestStatusOn(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
		want suggestion.Status
	}{
		{"should show an unanswered suggestion as suggested while its validity lasts", expiresAt.Add(-time.Nanosecond), suggestion.StatusSuggested},
		{"should never show an unanswered suggestion past its validity as suggested", expiresAt, suggestion.StatusExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := suggested().StatusOn(tt.now); got != tt.want {
				t.Errorf("StatusOn() = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("should show an answer as it was given, even past the validity", func(t *testing.T) {
		s := suggested()
		must(struct{}{}, accept(s, ana, suggestedAt.Add(time.Hour)))

		if got := s.StatusOn(expiresAt.Add(time.Hour)); got != suggestion.StatusAccepted {
			t.Errorf("StatusOn() = %v, want accepted", got)
		}
	})
}

func TestFromMemento(t *testing.T) {
	t.Run("should bring back a suggestion as it was stored, without recording events", func(t *testing.T) {
		s := suggested()
		must(struct{}{}, decline(s, ana, suggestedAt.Add(time.Hour)))
		s.RecordedEvents()

		got := must(suggestion.FromMemento(s.Memento()))

		if diff := cmp.Diff(s.Memento(), got.Memento(), cmp.AllowUnexported(mementoTypes...)); diff != "" {
			t.Errorf("FromMemento() mismatch (-want +got):\n%s", diff)
		}
		if recorded := got.RecordedEvents(); len(recorded) != 0 {
			t.Errorf("FromMemento() recorded %v, want nothing", eventNames(recorded))
		}
	})
	t.Run("should keep the rules of the state it was stored in", func(t *testing.T) {
		s := suggested()
		must(struct{}{}, accept(s, ana, suggestedAt.Add(time.Hour)))
		got := must(suggestion.FromMemento(s.Memento()))

		if err := decline(got, ana, suggestedAt.Add(2*time.Hour)); !errors.Is(err, suggestion.ErrAlreadyAnswered) {
			t.Errorf("Decline() of a stored accepted suggestion error = %v, want %v", err, suggestion.ErrAlreadyAnswered)
		}
	})
	t.Run("should refuse a status that does not exist", func(t *testing.T) {
		m := suggested().Memento()
		m.Status = suggestion.Status{}

		if _, err := suggestion.FromMemento(m); !errors.Is(err, suggestion.ErrStatus) {
			t.Errorf("FromMemento() error = %v, want %v", err, suggestion.ErrStatus)
		}
	})
}

var mementoTypes = []any{
	suggestion.ID{}, user.ID{}, suggestion.AgentKey{}, suggestion.Nature{}, suggestion.Origin{}, suggestion.Action{},
	suggestion.Rationale{}, suggestion.CheckedPoints{}, suggestion.CheckedPoint{}, suggestion.Status{}, suggestion.Answer{},
}
