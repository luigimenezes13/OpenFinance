package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// storeEnvelopes inserts every envelope with one statement, however many a
// synchronization records.
func storeEnvelopes(ctx context.Context, tx *sql.Tx, envelopes []Envelope) error {
	columns := envelopeColumns{}
	for _, envelope := range envelopes {
		columns.add(envelope)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO outbox_events (id, name, version, occurred_at, payload)
		SELECT * FROM unnest($1::uuid[], $2::text[], $3::integer[], $4::timestamptz[], $5::jsonb[])`,
		columns.ids, columns.names, columns.versions, columns.occurredAt, columns.payloads)
	if err != nil {
		return fmt.Errorf("outbox: store envelopes: %w", err)
	}
	return nil
}

type envelopeColumns struct {
	ids, names, payloads []string
	versions             []int32
	occurredAt           []time.Time
}

func (c *envelopeColumns) add(envelope Envelope) {
	c.ids = append(c.ids, envelope.ID.String())
	c.names = append(c.names, envelope.Name)
	c.versions = append(c.versions, int32(envelope.Version))
	c.occurredAt = append(c.occurredAt, envelope.OccurredAt)
	c.payloads = append(c.payloads, string(envelope.Payload))
}

func storedEnvelope(ctx context.Context, db *sql.DB, id uuid.UUID) (Envelope, error) {
	envelope := Envelope{ID: id}
	var payload []byte
	err := db.QueryRowContext(ctx, `SELECT name, version, occurred_at, payload FROM outbox_events WHERE id = $1`, id).
		Scan(&envelope.Name, &envelope.Version, &envelope.OccurredAt, &payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("outbox: read envelope %s: %w", id, err)
	}
	envelope.OccurredAt = envelope.OccurredAt.UTC()
	envelope.Payload = payload
	return envelope, nil
}
