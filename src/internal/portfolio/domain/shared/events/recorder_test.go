package events_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type happened struct{ name string }

func (h happened) Name() string          { return h.name }
func (h happened) OccurredAt() time.Time { return time.Time{} }

func TestRecorder(t *testing.T) {
	t.Run("should pull the events in the order they were recorded", func(t *testing.T) {
		var recorder events.Recorder
		recorder.Record(happened{"first"})
		recorder.Record(happened{"second"})

		got := recorder.Pull()

		want := []events.Event{happened{"first"}, happened{"second"}}
		if diff := cmp.Diff(want, got, cmp.AllowUnexported(happened{})); diff != "" {
			t.Errorf("Pull() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should forget the events once pulled", func(t *testing.T) {
		var recorder events.Recorder
		recorder.Record(happened{"first"})
		recorder.Pull()

		if got := recorder.Pull(); len(got) != 0 {
			t.Errorf("second Pull() = %v, want none", got)
		}
	})
}
