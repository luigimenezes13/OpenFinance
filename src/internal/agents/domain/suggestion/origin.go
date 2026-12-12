package suggestion

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Origin is the event that made the agent suggest: the id of the fact, not
// of its delivery, so a redelivered event has the same origin.
type Origin struct {
	eventID    uuid.UUID
	eventName  string
	occurredAt time.Time
}

func NewOrigin(eventID uuid.UUID, eventName string, occurredAt time.Time) (Origin, error) {
	if eventID == uuid.Nil || strings.TrimSpace(eventName) == "" || occurredAt.IsZero() {
		return Origin{}, ErrOrigin
	}
	return Origin{eventID: eventID, eventName: eventName, occurredAt: occurredAt}, nil
}

func (o Origin) EventID() uuid.UUID { return o.eventID }

func (o Origin) EventName() string { return o.eventName }

func (o Origin) OccurredAt() time.Time { return o.occurredAt }

func (o Origin) isGiven() bool { return o.eventID != uuid.Nil }
