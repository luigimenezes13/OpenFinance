// Package events has the ports of the domain events of the portfolio.
package events

import (
	"context"
	"time"
)

// Event is a fact that an aggregate root recorded, named in the past tense.
type Event interface {
	Name() string
	OccurredAt() time.Time
}

// Dispatcher publishes events after the change that recorded them was saved.
// It has no error to return: the change is already saved, and a dispatcher that
// can fail keeps the event and retries on its own.
type Dispatcher interface {
	Dispatch(ctx context.Context, recorded []Event)
}
