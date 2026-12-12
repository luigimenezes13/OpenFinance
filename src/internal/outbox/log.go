package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
)

// NewDomainEventLog writes every envelope of eventNames to the structured
// log, with every field of its payload. Writing a line twice is harmless, so
// it needs no deduplication. The payloads are what it logs: a field that must
// stay out of the log stays out of the payload too.
func NewDomainEventLog(logger *slog.Logger, eventNames ...string) Subscriber {
	return Subscriber{Name: "log.domain_event", Events: eventNames, Receive: domainEventLog{logger}.receive}
}

type domainEventLog struct {
	logger *slog.Logger
}

func (l domainEventLog) receive(ctx context.Context, envelope Envelope) error {
	fields, err := payloadFields(envelope.Payload)
	if err != nil {
		return fmt.Errorf("outbox: log %s %s: %w", envelope.Name, envelope.ID, err)
	}
	attributes := []slog.Attr{
		slog.String("event", envelope.Name),
		slog.Time("occurred_at", envelope.OccurredAt),
		slog.String("event_id", envelope.ID.String()),
		slog.Int("version", envelope.Version),
	}
	l.logger.LogAttrs(ctx, slog.LevelInfo, "domain event", append(attributes, fields...)...)
	return nil
}

func payloadFields(payload json.RawMessage) ([]slog.Attr, error) {
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, err
	}
	attributes := make([]slog.Attr, 0, len(fields))
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		attributes = append(attributes, slog.Any(key, fields[key]))
	}
	return attributes, nil
}
