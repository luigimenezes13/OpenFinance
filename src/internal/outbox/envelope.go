// Package outbox stores the events of a change in the transaction of that
// change, and delivers them to their subscribers through River, one job for
// each event and subscriber. It knows no bounded context: a context hands it
// its events and one mapper for each, and a subscriber only sees envelopes.
package outbox

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Event is a fact a bounded context recorded, named in the past tense.
type Event interface {
	Name() string
	OccurredAt() time.Time
}

// Envelope is what a subscriber receives, so a subscriber in another bounded
// context never imports the types of the producer.
//
// ID identifies the fact, not the delivery: a redelivery carries the same ID.
// Version changes only when the shape of Payload changes. Payload is stored
// as jsonb, so it arrives with the same content but not the same key order or
// spacing: compare it by content, never by bytes.
type Envelope struct {
	ID         uuid.UUID
	Name       string
	Version    int
	OccurredAt time.Time
	Payload    json.RawMessage
}
