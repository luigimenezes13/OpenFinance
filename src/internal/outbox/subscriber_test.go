package outbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

func ignore(context.Context, outbox.Envelope) error { return nil }

func TestNewSubscriptions(t *testing.T) {
	tests := []struct {
		name        string
		subscribers []outbox.Subscriber
		want        error
	}{
		{"should refuse two subscribers with the same name", []outbox.Subscriber{
			{Name: "audit", Events: []string{"ProbeHappened"}, Receive: ignore},
			{Name: "audit", Events: []string{"ProbeVanished"}, Receive: ignore},
		}, outbox.ErrDuplicateSubscriber},
		{"should refuse a subscriber without a name", []outbox.Subscriber{
			{Events: []string{"ProbeHappened"}, Receive: ignore},
		}, outbox.ErrIncompleteSubscriber},
		{"should refuse a subscriber that receives nothing", []outbox.Subscriber{
			{Name: "audit", Events: []string{"ProbeHappened"}},
		}, outbox.ErrIncompleteSubscriber},
		{"should accept subscribers with names of their own", []outbox.Subscriber{
			{Name: "audit", Events: []string{"ProbeHappened"}, Receive: ignore},
			{Name: "billing", Events: []string{"ProbeHappened"}, Receive: ignore},
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := outbox.NewSubscriptions(tt.subscribers...); !errors.Is(err, tt.want) {
				t.Errorf("NewSubscriptions() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestDomainEventLog(t *testing.T) {
	envelope := outbox.Envelope{
		ID:         uuid.MustParse("0193a3b0-0000-7000-8000-0000000000aa"),
		Name:       "ProbeHappened",
		Version:    3,
		OccurredAt: probeTime,
		Payload:    []byte(`{"label":"first","holding_id":"h-1"}`),
	}
	want := map[string]any{
		"level": "INFO", "msg": "domain event", "event": "ProbeHappened", "occurred_at": "2026-12-11T10:00:00Z",
		"event_id": "0193a3b0-0000-7000-8000-0000000000aa", "version": float64(3), "label": "first", "holding_id": "h-1",
	}
	tests := []struct {
		name       string
		deliveries int
	}{
		{"should log the name, the time, the id, the version and every field of the payload", 1},
		{"should log the same line again when the same envelope is delivered again", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			subscriber := outbox.NewDomainEventLog(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{ReplaceAttr: withoutTime})), "ProbeHappened")

			for range tt.deliveries {
				if err := subscriber.Receive(t.Context(), envelope); err != nil {
					t.Fatalf("Receive() error = %v", err)
				}
			}

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != tt.deliveries {
				t.Fatalf("logged %d lines, want %d", len(lines), tt.deliveries)
			}
			for _, line := range lines {
				var got map[string]any
				if err := json.Unmarshal([]byte(line), &got); err != nil {
					t.Fatalf("line is not JSON: %v", err)
				}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("line mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
	t.Run("should subscribe to the events it is given, under a stable name", func(t *testing.T) {
		subscriber := outbox.NewDomainEventLog(slog.New(slog.DiscardHandler), "ProbeHappened", "ProbeVanished")

		if subscriber.Name != "log.domain_event" || !cmp.Equal(subscriber.Events, []string{"ProbeHappened", "ProbeVanished"}) {
			t.Errorf("subscriber = %s %v, want log.domain_event on both events", subscriber.Name, subscriber.Events)
		}
	})
}

func withoutTime(_ []string, attribute slog.Attr) slog.Attr {
	if attribute.Key == slog.TimeKey {
		return slog.Attr{}
	}
	return attribute
}
