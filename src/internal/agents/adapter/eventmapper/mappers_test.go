package eventmapper_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	suggestedAt = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	ana         = must(user.NewID(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01")))
	eventID     = uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60")
)

func suggestionWith(id string) *suggestion.Suggestion {
	origin := must(suggestion.NewOrigin(eventID, "PositionRecorded", suggestedAt.Add(-time.Hour)))
	rationale := must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."))
	return must(suggestion.Suggest(must(suggestion.NewID(uuid.MustParse(id))), ana, must(suggestion.NewAgentKey("benchmark-watcher")),
		suggestion.Organization, origin, suggestion.ReviewPerformanceReport, rationale, suggestion.DefaultValidity(), suggestion.AdviceDisabled{}, suggestedAt))
}

func recordedEvents() []events.Event {
	accepted := suggestionWith("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b50")
	declined := suggestionWith("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b51")
	expired := suggestionWith("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b52")
	accepted.RecordedEvents()
	declined.RecordedEvents()
	expired.RecordedEvents()
	accepted.Accept(ana, suggestedAt.Add(time.Hour))
	declined.Decline(ana, suggestedAt.Add(time.Hour))
	expired.Expire(suggestedAt.Add(8 * 24 * time.Hour))
	return slices.Concat(suggestionWith("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b53").RecordedEvents(), accepted.RecordedEvents(), declined.RecordedEvents(), expired.RecordedEvents())
}

func TestMappers(t *testing.T) {
	mappers := must(outbox.NewMappers(eventmapper.All()...))
	answered := func(id string) map[string]any {
		return map[string]any{"suggestion_id": id, "recipient_id": ana.String(), "agent": "benchmark-watcher", "action": "review_performance_report"}
	}
	want := map[string]map[string]any{
		"ActionSuggested": {
			"suggestion_id": "9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b53", "recipient_id": ana.String(), "agent": "benchmark-watcher",
			"nature": "organization", "action": "review_performance_report", "origin_event_id": eventID.String(),
			"origin_event_name": "PositionRecorded", "expires_at": "2026-12-18T10:00:00Z",
		},
		"SuggestionAccepted": answered("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b50"),
		"SuggestionDeclined": answered("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b51"),
		"SuggestionExpired":  answered("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b52"),
	}
	for _, event := range recordedEvents() {
		t.Run("should map "+event.Name()+" to version 1 without the text the user reads", func(t *testing.T) {
			envelope, err := mappers.Seal(event)
			if err != nil {
				t.Fatalf("Seal() error = %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal(envelope.Payload, &got); err != nil {
				t.Fatalf("payload is not JSON: %v", err)
			}
			if diff := cmp.Diff(want[event.Name()], got); diff != "" || envelope.Version != 1 {
				t.Errorf("payload of %s version %d mismatch (-want +got):\n%s", event.Name(), envelope.Version, diff)
			}
		})
	}
	t.Run("should have a mapper for every event of a suggestion", func(t *testing.T) {
		if diff := cmp.Diff([]string{"ActionSuggested", "SuggestionAccepted", "SuggestionDeclined", "SuggestionExpired"}, mappers.EventNames()); diff != "" {
			t.Errorf("EventNames() mismatch (-want +got):\n%s", diff)
		}
	})
}
