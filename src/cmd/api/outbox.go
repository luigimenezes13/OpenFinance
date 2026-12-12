package main

import (
	"database/sql"
	"log/slog"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
)

// newOutbox gives the queue that delivers the events of the portfolio, with
// the structured log subscribed to every one of them, and the unit of work
// that the use cases of the portfolio run in.
func newOutbox(db *sql.DB, log *slog.Logger) (*outbox.Queue, *persistence.UnitOfWork, error) {
	mappers, err := outbox.NewMappers(eventmapper.All()...)
	if err != nil {
		return nil, nil, err
	}
	subscriptions, err := outbox.NewSubscriptions(outbox.NewDomainEventLog(log, mappers.EventNames()...))
	if err != nil {
		return nil, nil, err
	}
	queue, err := outbox.NewQueue(db, subscriptions, outbox.DefaultConfig(log))
	if err != nil {
		return nil, nil, err
	}
	return queue, persistence.NewUnitOfWork(db, queue.Writer(mappers)), nil
}
