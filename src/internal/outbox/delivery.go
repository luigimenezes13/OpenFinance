package outbox

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

// queueName keeps the deliveries away from the default queue, which the
// River client of deprecated works on when both share one database.
const queueName = "outbox"

// delivery is one envelope addressed to one subscriber. It is unique by
// subscriber and envelope, so the same fact is never queued twice for one
// subscriber. EventName is there for whoever reads the queue.
type delivery struct {
	Subscriber string    `json:"subscriber" river:"unique"`
	EventID    uuid.UUID `json:"event_id" river:"unique"`
	EventName  string    `json:"event_name"`
}

func (delivery) Kind() string { return "event_delivery" }

func (delivery) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueName, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// deliveryWorker reads the envelope of a delivery and hands it to its
// subscriber.
type deliveryWorker struct {
	river.WorkerDefaults[delivery]
	db            *sql.DB
	subscriptions *Subscriptions
}

// Work retries a delivery addressed to a subscriber this process does not
// know instead of cancelling it: during a rolling deploy an older process can
// fetch a delivery for a subscriber only the newer one has. A subscriber
// removed for good runs out of attempts and is discarded.
func (w *deliveryWorker) Work(ctx context.Context, job *river.Job[delivery]) error {
	receive, err := w.subscriptions.receiverOf(job.Args.Subscriber)
	if err != nil {
		return err
	}
	envelope, err := storedEnvelope(ctx, w.db, job.Args.EventID)
	if err != nil {
		return err
	}
	return receive(ctx, envelope)
}
