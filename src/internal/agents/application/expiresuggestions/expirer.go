// Package expiresuggestions is the use case of expiring every suggestion
// whose validity has passed without an answer.
package expiresuggestions

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

type Dependencies struct {
	Suggestions suggestion.Repository
	UnitOfWork  events.UnitOfWork
	Now         func() time.Time
}

type Expirer struct {
	dependencies Dependencies
}

func New(d Dependencies) *Expirer {
	return &Expirer{dependencies: d}
}

func (e *Expirer) Expire(ctx context.Context) error {
	now := e.dependencies.Now()
	return e.dependencies.UnitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		lapsed, err := e.dependencies.Suggestions.LapsedOn(ctx, now)
		if err != nil {
			return err
		}
		lapsed.ExpireOn(now)
		outbox.Record(lapsed.RecordedEvents()...)
		return e.dependencies.Suggestions.SaveAll(ctx, lapsed)
	})
}
