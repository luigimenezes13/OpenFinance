package suggestion

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// Suggestion is the aggregate root of one action an agent suggested to a
// user. The agent only creates it: answering is the recipient's, and expiring
// is the clock's.
type Suggestion struct {
	id          ID
	recipient   user.ID
	agent       AgentKey
	nature      Nature
	origin      Origin
	action      Action
	rationale   Rationale
	state       state
	suggestedAt time.Time
	expiresAt   time.Time
	answer      Answer
	recorder    events.Recorder
}

// Suggest creates a suggestion waiting for an answer until validity ends. A
// suggestion of investment advice exists only when policy allows it.
func Suggest(id ID, recipient user.ID, agent AgentKey, nature Nature, origin Origin, action Action, rationale Rationale, validity Validity, policy AdvicePolicy, now time.Time) (*Suggestion, error) {
	if err := requireComplete(id, recipient, agent, nature, origin, action, rationale, validity); err != nil {
		return nil, err
	}
	if !nature.PermittedBy(policy) {
		return nil, ErrAdviceDisabled
	}
	s := &Suggestion{
		id:          id,
		recipient:   recipient,
		agent:       agent,
		nature:      nature,
		origin:      origin,
		action:      action,
		rationale:   rationale,
		state:       suggested{},
		suggestedAt: now,
		expiresAt:   validity.endsAfter(now),
	}
	s.recorder.Record(s.suggested())
	return s, nil
}

func requireComplete(id ID, recipient user.ID, agent AgentKey, nature Nature, origin Origin, action Action, rationale Rationale, validity Validity) error {
	requirements := []struct {
		met     bool
		refusal error
	}{
		{id != ID{} && recipient != user.ID{}, ErrIdentity},
		{agent != AgentKey{}, ErrAgentKey},
		{nature.isKnown(), ErrNature},
		{origin.isGiven(), ErrOrigin},
		{action.isKnown(), ErrAction},
		{rationale.isGiven(), ErrRationale},
		{validity.isGiven(), ErrValidity},
	}
	for _, requirement := range requirements {
		if !requirement.met {
			return requirement.refusal
		}
	}
	return nil
}

func (s *Suggestion) suggested() ActionSuggested {
	return ActionSuggested{
		suggestion: s.id,
		recipient:  s.recipient,
		agent:      s.agent,
		nature:     s.nature,
		action:     s.action,
		origin:     s.origin,
		expiresAt:  s.expiresAt,
		occurredAt: s.suggestedAt,
	}
}

// Accept records that the recipient accepted. Nothing is executed. Only the
// recipient answers, once, and only before the validity ends: after it the
// suggestion expires instead, and Accept returns ErrExpired.
func (s *Suggestion) Accept(by user.ID, now time.Time) error {
	return s.respond(NewAnswer(by, now), accepted{})
}

// Decline records that the recipient declined, under the rules of Accept.
func (s *Suggestion) Decline(by user.ID, now time.Time) error {
	return s.respond(NewAnswer(by, now), declined{})
}

func (s *Suggestion) respond(answer Answer, outcome outcome) error {
	if answer.by != s.recipient {
		return ErrNotRecipient
	}
	return s.state.respond(s, answer, outcome)
}

// Expire ends a suggestion still waiting for an answer once its validity
// passed. Before that, or once answered, it does nothing.
func (s *Suggestion) Expire(now time.Time) {
	s.state.expire(s, now)
}

// StatusOn is the status as the user sees it at now: a suggestion past its
// validity is expired even before Expire records it.
func (s *Suggestion) StatusOn(now time.Time) Status {
	return s.state.statusOn(s, now)
}

func (s *Suggestion) ID() ID { return s.id }

func (s *Suggestion) RecordedEvents() []events.Event { return s.recorder.Pull() }

func (s *Suggestion) hasLapsedOn(now time.Time) bool { return !now.Before(s.expiresAt) }

func (s *Suggestion) close(outcome outcome, answer Answer) {
	s.state = outcome
	s.answer = answer
	s.recorder.Record(outcome.answered(s.factAt(answer.at)))
}

func (s *Suggestion) lapse() {
	s.state = expired{}
	s.recorder.Record(SuggestionExpired{s.factAt(s.expiresAt)})
}

func (s *Suggestion) factAt(at time.Time) answerFact {
	return answerFact{suggestion: s.id, recipient: s.recipient, agent: s.agent, action: s.action, occurredAt: at}
}
