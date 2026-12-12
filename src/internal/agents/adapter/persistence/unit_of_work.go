// Package persistence stores the suggestions of the agents in Postgres, and
// runs their changes in transactions that also write their events.
package persistence

import (
	"context"
	"database/sql"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

// EventWriter stores events inside a transaction that is still open.
type EventWriter interface {
	Record(ctx context.Context, tx *sql.Tx, recorded ...outbox.Event) error
}

// UnitOfWork runs a change of the agents in one Postgres transaction, and
// writes the events of the change in that transaction before the commit.
type UnitOfWork struct {
	db     *sql.DB
	writer EventWriter
}

var _ events.UnitOfWork = (*UnitOfWork)(nil)

func NewUnitOfWork(db *sql.DB, writer EventWriter) *UnitOfWork {
	return &UnitOfWork{db: db, writer: writer}
}

func (u *UnitOfWork) Run(ctx context.Context, change func(ctx context.Context, outbox events.Outbox) error) error {
	return postgres.InTransaction(ctx, u.db, func(ctx context.Context, tx *sql.Tx) error {
		pending := &pendingEvents{}
		if err := change(ctx, pending); err != nil {
			return err
		}
		return u.writer.Record(ctx, tx, pending.recorded...)
	})
}

type pendingEvents struct {
	recorded []outbox.Event
}

func (p *pendingEvents) Record(recorded ...events.Event) {
	for _, event := range recorded {
		p.recorded = append(p.recorded, event)
	}
}
