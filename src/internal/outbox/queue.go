package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
)

const fetchCooldown = 100 * time.Millisecond

// Config sizes the worker. PollInterval is how long a committed event may wait
// to be fetched: the queue polls, with no LISTEN/NOTIFY, so it also works
// behind a connection pooler.
type Config struct {
	MaxWorkers   int
	JobTimeout   time.Duration
	PollInterval time.Duration
	Logger       *slog.Logger
}

func DefaultConfig(logger *slog.Logger) Config {
	return Config{MaxWorkers: 10, JobTimeout: 30 * time.Second, PollInterval: time.Second, Logger: logger}
}

// Queue is the River client that delivers the envelopes, running inside the
// process that records them.
type Queue struct {
	client        *river.Client[*sql.Tx]
	subscriptions *Subscriptions
	tasks         *tasks
}

func NewQueue(db *sql.DB, subscriptions *Subscriptions, config Config) (*Queue, error) {
	scheduled := &tasks{byName: map[string]Task{}}
	workers := river.NewWorkers()
	river.AddWorker(workers, &deliveryWorker{db: db, subscriptions: subscriptions})
	river.AddWorker(workers, &periodicWorker{tasks: scheduled})
	client, err := river.NewClient(riverdatabasesql.New(db), &river.Config{
		PollOnly:          true,
		FetchPollInterval: config.PollInterval,
		FetchCooldown:     min(fetchCooldown, config.PollInterval),
		Queues:            map[string]river.QueueConfig{queueName: {MaxWorkers: config.MaxWorkers}},
		Workers:           workers,
		JobTimeout:        config.JobTimeout,
		Logger:            config.Logger.With(slog.String("component", "river")),
	})
	if err != nil {
		return nil, fmt.Errorf("outbox: river client: %w", err)
	}
	return &Queue{client: client, subscriptions: subscriptions, tasks: scheduled}, nil
}

// Writer records events through this queue, with mappers to seal them.
func (q *Queue) Writer(mappers Mappers) *Writer {
	return &Writer{mappers: mappers, subscriptions: q.subscriptions, client: q.client}
}

// Start detaches the queue from ctx on purpose: cancelling the context River
// was started with is a hard stop that cancels the deliveries running, while
// a signal should only begin the graceful Stop.
func (q *Queue) Start(ctx context.Context) error {
	if err := q.client.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("outbox: start: %w", err)
	}
	return nil
}

// Stop lets the running deliveries finish for grace, then cancels them for
// another grace. A cancelled delivery is not lost: River records a failed
// attempt and retries it. Only a process that dies mid-delivery leaves it
// running, and River's rescuer makes it available again later.
func (q *Queue) Stop(grace time.Duration) error {
	gentle, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := q.client.Stop(gentle)
	if !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	hard, cancelHard := context.WithTimeout(context.Background(), grace)
	defer cancelHard()
	return q.client.StopAndCancel(hard)
}
