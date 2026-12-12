package main

import (
	"database/sql"
	"log/slog"

	agentsevents "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/eventmapper"
	agentspersistence "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
)

// outboxWiring is the queue that delivers the events of every context, the
// subscriptions it reads, and the unit of work each context runs in.
type outboxWiring struct {
	queue         *outbox.Queue
	subscriptions *outbox.Subscriptions
	portfolio     *persistence.UnitOfWork
	agents        *agentspersistence.UnitOfWork
}

// newOutbox subscribes the structured log to every event. A subscriber that
// needs the queue to do its work joins the subscriptions before the queue
// starts.
func newOutbox(db *sql.DB, log *slog.Logger, config outbox.Config) (outboxWiring, error) {
	mappers, err := outbox.NewMappers(append(eventmapper.All(), agentsevents.All()...)...)
	if err != nil {
		return outboxWiring{}, err
	}
	subscriptions, err := outbox.NewSubscriptions(outbox.NewDomainEventLog(log, mappers.EventNames()...))
	if err != nil {
		return outboxWiring{}, err
	}
	queue, err := outbox.NewQueue(db, subscriptions, config)
	if err != nil {
		return outboxWiring{}, err
	}
	writer := queue.Writer(mappers)
	return outboxWiring{
		queue:         queue,
		subscriptions: subscriptions,
		portfolio:     persistence.NewUnitOfWork(db, writer),
		agents:        agentspersistence.NewUnitOfWork(db, writer),
	}, nil
}
