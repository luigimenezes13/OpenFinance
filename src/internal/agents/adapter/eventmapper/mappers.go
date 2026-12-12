// Package eventmapper turns each event of the agents into the payload of its
// envelope, with one mapper and one version for each event. A payload carries
// identities and codes, and leaves out the text the user reads: the log
// subscriber writes it as it is. Changing the shape of a payload is a new
// version.
package eventmapper

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

// All are the mappers of every event the agents record.
func All() []outbox.Mapper {
	return []outbox.Mapper{ActionSuggested(), SuggestionAccepted(), SuggestionDeclined(), SuggestionExpired()}
}

type actionSuggestedV1 struct {
	SuggestionID    string    `json:"suggestion_id"`
	RecipientID     string    `json:"recipient_id"`
	Agent           string    `json:"agent"`
	Nature          string    `json:"nature"`
	Action          string    `json:"action"`
	OriginEventID   string    `json:"origin_event_id"`
	OriginEventName string    `json:"origin_event_name"`
	ExpiresAt       time.Time `json:"expires_at"`
}

func ActionSuggested() outbox.Mapper {
	return outbox.MapperFor(suggestion.ActionSuggested{}.Name(), 1, func(suggested suggestion.ActionSuggested) actionSuggestedV1 {
		origin := suggested.Origin()
		return actionSuggestedV1{
			SuggestionID:    suggested.Suggestion().String(),
			RecipientID:     suggested.Recipient().String(),
			Agent:           suggested.Agent().String(),
			Nature:          suggested.Nature().Code(),
			Action:          suggested.Action().Code(),
			OriginEventID:   origin.EventID().String(),
			OriginEventName: origin.EventName(),
			ExpiresAt:       suggested.ExpiresAt().UTC(),
		}
	})
}

type answeredV1 struct {
	SuggestionID string `json:"suggestion_id"`
	RecipientID  string `json:"recipient_id"`
	Agent        string `json:"agent"`
	Action       string `json:"action"`
}

// answered is what an answer and an expiry tell about the suggestion.
type answered interface {
	outbox.Event
	Suggestion() suggestion.ID
	Recipient() user.ID
	Agent() suggestion.AgentKey
	Action() suggestion.Action
}

func answeredPayload[E answered](event E) answeredV1 {
	return answeredV1{
		SuggestionID: event.Suggestion().String(),
		RecipientID:  event.Recipient().String(),
		Agent:        event.Agent().String(),
		Action:       event.Action().Code(),
	}
}

func SuggestionAccepted() outbox.Mapper {
	return outbox.MapperFor(suggestion.SuggestionAccepted{}.Name(), 1, answeredPayload[suggestion.SuggestionAccepted])
}

func SuggestionDeclined() outbox.Mapper {
	return outbox.MapperFor(suggestion.SuggestionDeclined{}.Name(), 1, answeredPayload[suggestion.SuggestionDeclined])
}

func SuggestionExpired() outbox.Mapper {
	return outbox.MapperFor(suggestion.SuggestionExpired{}.Name(), 1, answeredPayload[suggestion.SuggestionExpired])
}
