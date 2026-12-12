package suggestion

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// ActionSuggested occurred when the agent suggested the action.
type ActionSuggested struct {
	suggestion ID
	recipient  user.ID
	agent      AgentKey
	nature     Nature
	action     Action
	origin     Origin
	expiresAt  time.Time
	occurredAt time.Time
}

func (e ActionSuggested) Name() string { return "ActionSuggested" }

func (e ActionSuggested) OccurredAt() time.Time { return e.occurredAt }

func (e ActionSuggested) Suggestion() ID { return e.suggestion }

func (e ActionSuggested) Recipient() user.ID { return e.recipient }

func (e ActionSuggested) Agent() AgentKey { return e.agent }

func (e ActionSuggested) Nature() Nature { return e.nature }

func (e ActionSuggested) Action() Action { return e.action }

func (e ActionSuggested) Origin() Origin { return e.origin }

func (e ActionSuggested) ExpiresAt() time.Time { return e.expiresAt }

// answerFact is what the events of an answer and of an expiry carry.
type answerFact struct {
	suggestion ID
	recipient  user.ID
	agent      AgentKey
	action     Action
	occurredAt time.Time
}

func (f answerFact) OccurredAt() time.Time { return f.occurredAt }

func (f answerFact) Suggestion() ID { return f.suggestion }

func (f answerFact) Recipient() user.ID { return f.recipient }

func (f answerFact) Agent() AgentKey { return f.agent }

func (f answerFact) Action() Action { return f.action }

// SuggestionAccepted occurred when the recipient accepted. Nothing was
// executed: accepting only records the answer.
type SuggestionAccepted struct{ answerFact }

func (SuggestionAccepted) Name() string { return "SuggestionAccepted" }

// SuggestionDeclined occurred when the recipient declined.
type SuggestionDeclined struct{ answerFact }

func (SuggestionDeclined) Name() string { return "SuggestionDeclined" }

// SuggestionExpired occurred at the end of the validity of a suggestion that
// had no answer, whenever it was noticed.
type SuggestionExpired struct{ answerFact }

func (SuggestionExpired) Name() string { return "SuggestionExpired" }
