package suggestion

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
)

// state is what a suggestion accepts to do in its status. Only suggested
// accepts an answer or expires; the final states refuse every change.
type state interface {
	status() Status
	respond(s *Suggestion, answer Answer, outcome outcome) error
	expire(s *Suggestion, now time.Time)
	statusOn(s *Suggestion, now time.Time) Status
}

// outcome is a final state an answer leads to, with the event it records.
type outcome interface {
	state
	answered(fact answerFact) events.Event
}

type suggested struct{}

func (suggested) status() Status { return StatusSuggested }

// respond after the validity expires the suggestion instead of answering it:
// the answer came too late, and the user learns it from ErrExpired.
func (suggested) respond(s *Suggestion, answer Answer, outcome outcome) error {
	if s.hasLapsedOn(answer.at) {
		s.lapse()
		return ErrExpired
	}
	s.close(outcome, answer)
	return nil
}

func (suggested) expire(s *Suggestion, now time.Time) {
	if !s.hasLapsedOn(now) {
		return
	}
	s.lapse()
}

func (suggested) statusOn(s *Suggestion, now time.Time) Status {
	if s.hasLapsedOn(now) {
		return StatusExpired
	}
	return StatusSuggested
}

// final is what the three final states share: nothing expires them.
type final struct{}

func (final) expire(*Suggestion, time.Time) {}

type accepted struct{ final }

func (accepted) status() Status { return StatusAccepted }

func (accepted) statusOn(*Suggestion, time.Time) Status { return StatusAccepted }

func (accepted) respond(*Suggestion, Answer, outcome) error { return ErrAlreadyAnswered }

func (accepted) answered(fact answerFact) events.Event { return SuggestionAccepted{fact} }

type declined struct{ final }

func (declined) status() Status { return StatusDeclined }

func (declined) statusOn(*Suggestion, time.Time) Status { return StatusDeclined }

func (declined) respond(*Suggestion, Answer, outcome) error { return ErrAlreadyAnswered }

func (declined) answered(fact answerFact) events.Event { return SuggestionDeclined{fact} }

type expired struct{ final }

func (expired) status() Status { return StatusExpired }

func (expired) statusOn(*Suggestion, time.Time) Status { return StatusExpired }

func (expired) respond(*Suggestion, Answer, outcome) error { return ErrExpired }
