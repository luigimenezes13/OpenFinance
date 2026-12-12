// Package events has the ports of the domain events of the agents.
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

// Outbox takes the events of the aggregates a change saved.
type Outbox interface {
	Record(recorded ...Event)
}

// UnitOfWork runs a change of the agents as one transaction, whose boundary
// the use case decides.
//
// The events the change hands to the outbox are stored in that same
// transaction, so they are delivered if and only if the change commits: an
// error from the change, from storing its events or from the commit undoes
// all of it, and Run returns that error. Every read and write of the change
// must use the ctx it receives, or it escapes the transaction.
type UnitOfWork interface {
	Run(ctx context.Context, change func(ctx context.Context, outbox Outbox) error) error
}
