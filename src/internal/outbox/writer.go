package outbox

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/riverqueue/river"
)

// Writer stores events and queues their deliveries inside the transaction of
// the change that recorded them, so they are delivered if and only if that
// change commits.
type Writer struct {
	mappers       Mappers
	subscriptions *Subscriptions
	client        *river.Client[*sql.Tx]
}

// Record stores an envelope for each event and queues one delivery for each
// of its subscribers, all in tx: one statement for the envelopes and one for
// the deliveries, however many events there are.
func (w *Writer) Record(ctx context.Context, tx *sql.Tx, recorded ...Event) error {
	envelopes, err := w.mappers.sealAll(recorded)
	if err != nil || len(envelopes) == 0 {
		return err
	}
	if err := storeEnvelopes(ctx, tx, envelopes); err != nil {
		return err
	}
	return w.queue(ctx, tx, envelopes)
}

func (w *Writer) queue(ctx context.Context, tx *sql.Tx, envelopes []Envelope) error {
	deliveries := w.deliveriesOf(envelopes)
	if len(deliveries) == 0 {
		return nil
	}
	if _, err := w.client.InsertManyTx(ctx, tx, deliveries); err != nil {
		return fmt.Errorf("outbox: queue deliveries: %w", err)
	}
	return nil
}

func (w *Writer) deliveriesOf(envelopes []Envelope) []river.InsertManyParams {
	var deliveries []river.InsertManyParams
	for _, envelope := range envelopes {
		deliveries = append(deliveries, w.deliveriesFor(envelope)...)
	}
	return deliveries
}

func (w *Writer) deliveriesFor(envelope Envelope) []river.InsertManyParams {
	subscribers := w.subscriptions.subscribersOf(envelope.Name)
	deliveries := make([]river.InsertManyParams, 0, len(subscribers))
	for _, subscriber := range subscribers {
		deliveries = append(deliveries, river.InsertManyParams{
			Args: delivery{Subscriber: subscriber, EventID: envelope.ID, EventName: envelope.Name},
		})
	}
	return deliveries
}
