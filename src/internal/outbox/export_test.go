package outbox

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

func QueueDelivery(ctx context.Context, queue *Queue, subscriber string, eventID uuid.UUID) error {
	_, err := queue.client.Insert(ctx, delivery{Subscriber: subscriber, EventID: eventID, EventName: "ProbeHappened"}, nil)
	return err
}

func WorkDelivery(ctx context.Context, queue *Queue, db *sql.DB, subscriber string, eventID uuid.UUID) error {
	worker := &deliveryWorker{db: db, subscriptions: queue.subscriptions}
	return worker.Work(ctx, &river.Job[delivery]{Args: delivery{Subscriber: subscriber, EventID: eventID}})
}

func WorkTask(ctx context.Context, queue *Queue, task string) error {
	worker := &periodicWorker{tasks: queue.tasks}
	return worker.Work(ctx, &river.Job[periodicRun]{Args: periodicRun{Task: task}})
}
