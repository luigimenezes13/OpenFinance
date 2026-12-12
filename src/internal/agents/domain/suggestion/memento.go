package suggestion

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// Memento is the state of a Suggestion, for the repository to store and load.
// Answer is the zero value while nobody answered.
type Memento struct {
	ID          ID
	Recipient   user.ID
	Agent       AgentKey
	Nature      Nature
	Origin      Origin
	Action      Action
	Rationale   Rationale
	Status      Status
	SuggestedAt time.Time
	ExpiresAt   time.Time
	Answer      Answer
}

func (s *Suggestion) Memento() Memento {
	return Memento{
		ID:          s.id,
		Recipient:   s.recipient,
		Agent:       s.agent,
		Nature:      s.nature,
		Origin:      s.origin,
		Action:      s.action,
		Rationale:   s.rationale,
		Status:      s.state.status(),
		SuggestedAt: s.suggestedAt,
		ExpiresAt:   s.expiresAt,
		Answer:      s.answer,
	}
}

// FromMemento brings back a Suggestion that was stored, in the state it was
// stored in. It records no event, and refuses a status that does not exist.
func FromMemento(m Memento) (*Suggestion, error) {
	current, err := stateOf(m.Status)
	if err != nil {
		return nil, err
	}
	return &Suggestion{
		id:          m.ID,
		recipient:   m.Recipient,
		agent:       m.Agent,
		nature:      m.Nature,
		origin:      m.Origin,
		action:      m.Action,
		rationale:   m.Rationale,
		state:       current,
		suggestedAt: m.SuggestedAt,
		expiresAt:   m.ExpiresAt,
		answer:      m.Answer,
	}, nil
}
