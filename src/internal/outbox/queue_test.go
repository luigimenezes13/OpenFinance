package outbox_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

const deliveryTimeout = 15 * time.Second

var (
	errChangeFailed     = errors.New("change failed")
	errSubscriberFailed = errors.New("subscriber failed")
)

type harness struct {
	db            *sql.DB
	queue         *outbox.Queue
	writer        *outbox.Writer
	subscriptions *outbox.Subscriptions
}

func newHarness(t *testing.T, subscribers ...outbox.Subscriber) harness {
	t.Helper()
	db := postgrestest.New(t)
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE ledger (label text NOT NULL)`); err != nil {
		t.Fatalf("create ledger: %v", err)
	}
	subscriptions, err := outbox.NewSubscriptions(subscribers...)
	if err != nil {
		t.Fatalf("NewSubscriptions() error = %v", err)
	}
	config := outbox.Config{MaxWorkers: 2, JobTimeout: 5 * time.Second, PollInterval: 20 * time.Millisecond, Logger: slog.New(slog.DiscardHandler)}
	queue, err := outbox.NewQueue(db, subscriptions, config)
	if err != nil {
		t.Fatalf("NewQueue() error = %v", err)
	}
	return harness{db: db, queue: queue, writer: queue.Writer(probeMappers(t)), subscriptions: subscriptions}
}

func (h harness) change(ctx context.Context, label string, after error, recorded ...outbox.Event) error {
	return postgres.InTransaction(ctx, h.db, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO ledger (label) VALUES ($1)`, label); err != nil {
			return err
		}
		if err := h.writer.Record(ctx, tx, recorded...); err != nil {
			return err
		}
		return after
	})
}

func (h harness) count(t *testing.T, query string) int {
	t.Helper()
	var total int
	if err := h.db.QueryRowContext(t.Context(), query).Scan(&total); err != nil {
		t.Fatalf("count: %v", err)
	}
	return total
}

func (h harness) start(t *testing.T) {
	t.Helper()
	if err := h.queue.Start(t.Context()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() {
		if err := h.queue.Stop(5 * time.Second); err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	})
}

type spy struct {
	failFirst bool
	mutex     sync.Mutex
	delivered []outbox.Envelope
	arrived   chan struct{}
}

func newSpy(failFirst bool) *spy {
	return &spy{failFirst: failFirst, arrived: make(chan struct{}, 10)}
}

func (s *spy) subscriber(name string) outbox.Subscriber {
	return outbox.Subscriber{Name: name, Events: []string{"ProbeHappened"}, Receive: s.receive}
}

func (s *spy) receive(_ context.Context, envelope outbox.Envelope) error {
	s.mutex.Lock()
	s.delivered = append(s.delivered, envelope)
	attempt := len(s.delivered)
	s.mutex.Unlock()
	s.arrived <- struct{}{}
	if s.failFirst && attempt == 1 {
		return errSubscriberFailed
	}
	return nil
}

func (s *spy) deliveries() []outbox.Envelope {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]outbox.Envelope(nil), s.delivered...)
}

func (s *spy) await(t *testing.T, want int) {
	t.Helper()
	deadline := time.After(deliveryTimeout)
	for received := range want {
		select {
		case <-s.arrived:
		case <-deadline:
			t.Fatalf("received %d deliveries, want %d", received, want)
		}
	}
}

func TestWriter(t *testing.T) {
	t.Run("should store the envelope and queue one delivery per subscriber in the transaction of the change", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"), newSpy(false).subscriber("billing"))

		if err := h.change(t.Context(), "first", nil, probeHappened{label: "first"}); err != nil {
			t.Fatalf("change error = %v", err)
		}

		if got := h.count(t, `SELECT count(*) FROM ledger`); got != 1 {
			t.Errorf("ledger rows = %d, want 1", got)
		}
		if got := h.count(t, `SELECT count(*) FROM outbox_events WHERE name = 'ProbeHappened' AND version = 3 AND payload = '{"label":"first"}'`); got != 1 {
			t.Errorf("stored envelopes = %d, want 1", got)
		}
		queued := h.count(t, `SELECT count(*) FROM river_job j JOIN outbox_events e ON e.id = (j.args->>'event_id')::uuid
			WHERE j.kind = 'event_delivery' AND j.queue = 'outbox' AND j.args->>'subscriber' IN ('audit', 'billing')`)
		if queued != 2 {
			t.Errorf("queued deliveries = %d, want 2", queued)
		}
	})
	t.Run("should store and queue nothing when the change fails after recording", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))

		err := h.change(t.Context(), "first", errChangeFailed, probeHappened{label: "first"})

		if !errors.Is(err, errChangeFailed) {
			t.Fatalf("change error = %v, want %v", err, errChangeFailed)
		}
		for table, query := range map[string]string{
			"ledger":        `SELECT count(*) FROM ledger`,
			"outbox_events": `SELECT count(*) FROM outbox_events`,
			"river_job":     `SELECT count(*) FROM river_job`,
		} {
			if got := h.count(t, query); got != 0 {
				t.Errorf("%s rows = %d, want 0", table, got)
			}
		}
	})
	t.Run("should refuse an event without a mapper, so the change rolls back", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))

		err := h.change(t.Context(), "first", nil, probeVanished{})

		if !errors.Is(err, outbox.ErrUnmappedEvent) {
			t.Fatalf("change error = %v, want %v", err, outbox.ErrUnmappedEvent)
		}
		if got := h.count(t, `SELECT count(*) FROM ledger`); got != 0 {
			t.Errorf("ledger rows = %d, want 0", got)
		}
	})
	t.Run("should store an event nobody subscribes to without queueing a delivery", func(t *testing.T) {
		h := newHarness(t)

		if err := h.change(t.Context(), "first", nil, probeHappened{label: "first"}); err != nil {
			t.Fatalf("change error = %v", err)
		}

		if got := h.count(t, `SELECT count(*) FROM outbox_events`); got != 1 {
			t.Errorf("stored envelopes = %d, want 1", got)
		}
		if got := h.count(t, `SELECT count(*) FROM river_job`); got != 0 {
			t.Errorf("queued deliveries = %d, want 0", got)
		}
	})
	t.Run("should store many events and their deliveries at once", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))
		recorded := make([]outbox.Event, 500)
		for i := range recorded {
			recorded[i] = probeHappened{label: "many"}
		}

		if err := h.change(t.Context(), "many", nil, recorded...); err != nil {
			t.Fatalf("change error = %v", err)
		}

		if got := h.count(t, `SELECT count(*) FROM river_job`); got != 500 {
			t.Errorf("queued deliveries = %d, want 500", got)
		}
	})
	t.Run("should queue the same delivery for the same subscriber only once", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))
		eventID := uuid.MustParse("0193a3b0-0000-7000-8000-0000000000bb")

		for range 2 {
			if err := outbox.QueueDelivery(t.Context(), h.queue, "audit", eventID); err != nil {
				t.Fatalf("QueueDelivery() error = %v", err)
			}
		}

		if got := h.count(t, `SELECT count(*) FROM river_job`); got != 1 {
			t.Errorf("queued deliveries = %d, want 1", got)
		}
	})
}

func TestQueue(t *testing.T) {
	t.Run("should deliver the envelope of a committed event to its subscriber", func(t *testing.T) {
		audit := newSpy(false)
		h := newHarness(t, audit.subscriber("audit"))
		h.start(t)

		if err := h.change(t.Context(), "first", nil, probeHappened{label: "first"}); err != nil {
			t.Fatalf("change error = %v", err)
		}
		audit.await(t, 1)

		got := audit.deliveries()[0]
		var payload probePayload
		if err := json.Unmarshal(got.Payload, &payload); err != nil {
			t.Fatalf("payload %s is not JSON: %v", got.Payload, err)
		}
		if got.ID == uuid.Nil || got.Name != "ProbeHappened" || got.Version != 3 || !got.OccurredAt.Equal(probeTime) {
			t.Errorf("envelope = %+v, want ProbeHappened version 3 with an id", got)
		}
		if diff := cmp.Diff(probePayload{Label: "first"}, payload); diff != "" {
			t.Errorf("payload mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should retry a failing subscriber without holding back or repeating the one that succeeded", func(t *testing.T) {
		flaky, steady := newSpy(true), newSpy(false)
		h := newHarness(t, flaky.subscriber("flaky"), steady.subscriber("steady"))
		h.start(t)

		if err := h.change(t.Context(), "first", nil, probeHappened{label: "first"}); err != nil {
			t.Fatalf("change error = %v", err)
		}
		steady.await(t, 1)
		flaky.await(t, 2)

		attempts := flaky.deliveries()
		if attempts[0].ID != attempts[1].ID {
			t.Errorf("the retry carried another envelope: %s then %s", attempts[0].ID, attempts[1].ID)
		}
		if got := len(steady.deliveries()); got != 1 {
			t.Errorf("steady received %d deliveries, want 1", got)
		}
	})
	t.Run("should fail a delivery addressed to a subscriber it does not know, so River tries it again", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))

		err := outbox.WorkDelivery(t.Context(), h.queue, h.db, "billing", uuid.MustParse("0193a3b0-0000-7000-8000-0000000000cc"))

		if !errors.Is(err, outbox.ErrUnknownSubscriber) {
			t.Errorf("Work() error = %v, want %v", err, outbox.ErrUnknownSubscriber)
		}
	})
}

func TestSubscriptionsSubscribe(t *testing.T) {
	t.Run("should deliver to a subscriber that joined after the queue was built and before it started", func(t *testing.T) {
		h := newHarness(t)
		late := newSpy(false)
		if err := h.subscriptions.Subscribe(late.subscriber("late")); err != nil {
			t.Fatalf("Subscribe() error = %v", err)
		}
		h.start(t)

		if err := h.change(t.Context(), "first", nil, probeHappened{label: "first"}); err != nil {
			t.Fatalf("change error = %v", err)
		}
		late.await(t, 1)

		if got := late.deliveries()[0].Name; got != "ProbeHappened" {
			t.Errorf("delivered %s, want ProbeHappened", got)
		}
	})
	t.Run("should refuse a second subscriber with a name already taken", func(t *testing.T) {
		h := newHarness(t, newSpy(false).subscriber("audit"))

		if err := h.subscriptions.Subscribe(newSpy(false).subscriber("audit")); !errors.Is(err, outbox.ErrDuplicateSubscriber) {
			t.Errorf("Subscribe() error = %v, want %v", err, outbox.ErrDuplicateSubscriber)
		}
	})
}

func TestQueueEvery(t *testing.T) {
	t.Run("should run a periodic task as soon as the queue starts", func(t *testing.T) {
		h := newHarness(t)
		ran := make(chan struct{}, 10)
		if err := h.queue.Every("probe.sweep", time.Hour, func(context.Context) error { ran <- struct{}{}; return nil }); err != nil {
			t.Fatalf("Every() error = %v", err)
		}
		h.start(t)

		select {
		case <-ran:
		case <-time.After(deliveryTimeout):
			t.Fatal("the periodic task never ran")
		}
	})
	t.Run("should refuse two periodic tasks with the same name", func(t *testing.T) {
		h := newHarness(t)
		task := func(context.Context) error { return nil }
		if err := h.queue.Every("probe.sweep", time.Hour, task); err != nil {
			t.Fatalf("Every() error = %v", err)
		}

		if err := h.queue.Every("probe.sweep", time.Hour, task); !errors.Is(err, outbox.ErrDuplicateTask) {
			t.Errorf("Every() error = %v, want %v", err, outbox.ErrDuplicateTask)
		}
	})
	t.Run("should fail a run of a task it does not know, so River tries it again", func(t *testing.T) {
		h := newHarness(t)

		if err := outbox.WorkTask(t.Context(), h.queue, "probe.unknown"); !errors.Is(err, outbox.ErrUnknownTask) {
			t.Errorf("Work() error = %v, want %v", err, outbox.ErrUnknownTask)
		}
	})
}
