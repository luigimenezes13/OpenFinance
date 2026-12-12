package outbox_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

var probeTime = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

type probeHappened struct{ label string }

func (probeHappened) Name() string          { return "ProbeHappened" }
func (probeHappened) OccurredAt() time.Time { return probeTime }

type probeVanished struct{}

func (probeVanished) Name() string          { return "ProbeVanished" }
func (probeVanished) OccurredAt() time.Time { return probeTime }

type probePayload struct {
	Label string `json:"label"`
}

func probeMapper() outbox.Mapper {
	return outbox.MapperFor("ProbeHappened", 3, func(event probeHappened) probePayload {
		return probePayload{Label: event.label}
	})
}

func probeMappers(t *testing.T) outbox.Mappers {
	t.Helper()
	mappers, err := outbox.NewMappers(probeMapper())
	if err != nil {
		t.Fatalf("NewMappers() error = %v", err)
	}
	return mappers
}

func TestMappers(t *testing.T) {
	t.Run("should seal an event into an envelope with its name, version, time and payload", func(t *testing.T) {
		got, err := probeMappers(t).Seal(probeHappened{label: "first"})

		if err != nil {
			t.Fatalf("Seal() error = %v", err)
		}
		want := outbox.Envelope{Name: "ProbeHappened", Version: 3, OccurredAt: probeTime, Payload: []byte(`{"label":"first"}`)}
		if diff := cmp.Diff(want, got, cmpopts.IgnoreFields(outbox.Envelope{}, "ID")); diff != "" {
			t.Errorf("Seal() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should give every envelope an id of its own", func(t *testing.T) {
		mappers := probeMappers(t)
		first, _ := mappers.Seal(probeHappened{label: "first"})
		second, _ := mappers.Seal(probeHappened{label: "first"})

		if first.ID == uuid.Nil || first.ID == second.ID {
			t.Errorf("ids = %s and %s, want two different ids", first.ID, second.ID)
		}
	})
	t.Run("should refuse an event without a mapper", func(t *testing.T) {
		if _, err := probeMappers(t).Seal(probeVanished{}); !errors.Is(err, outbox.ErrUnmappedEvent) {
			t.Errorf("Seal() error = %v, want %v", err, outbox.ErrUnmappedEvent)
		}
	})
	t.Run("should refuse two mappers for one event", func(t *testing.T) {
		if _, err := outbox.NewMappers(probeMapper(), probeMapper()); !errors.Is(err, outbox.ErrDuplicateMapper) {
			t.Errorf("NewMappers() error = %v, want %v", err, outbox.ErrDuplicateMapper)
		}
	})
	t.Run("should name the events it maps, in order", func(t *testing.T) {
		vanished := outbox.MapperFor("ProbeVanished", 1, func(probeVanished) struct{} { return struct{}{} })
		mappers, err := outbox.NewMappers(vanished, probeMapper())
		if err != nil {
			t.Fatalf("NewMappers() error = %v", err)
		}

		if diff := cmp.Diff([]string{"ProbeHappened", "ProbeVanished"}, mappers.EventNames()); diff != "" {
			t.Errorf("EventNames() mismatch (-want +got):\n%s", diff)
		}
	})
}
