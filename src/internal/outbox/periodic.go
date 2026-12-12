package outbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"
)

var (
	ErrDuplicateTask = errors.New("outbox: periodic task name already taken")
	ErrUnknownTask   = errors.New("outbox: run addressed to an unknown periodic task")
)

// Task is work that a bounded context runs on a schedule, such as sweeping
// what expired. It must be safe to run more than once and at any moment: a
// run that fails is retried like a delivery.
type Task func(ctx context.Context) error

// periodicRun is one run of a task, inserted by the leader of the queue on
// the schedule of the task.
type periodicRun struct {
	Task string `json:"task"`
}

func (periodicRun) Kind() string { return "periodic_task" }

func (periodicRun) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueName}
}

// tasks knows the periodic tasks by name. They are all registered before the
// queue starts, so they are only read while it runs.
type tasks struct {
	byName map[string]Task
}

func (t *tasks) add(name string, task Task) error {
	if _, taken := t.byName[name]; taken {
		return fmt.Errorf("%w: %s", ErrDuplicateTask, name)
	}
	t.byName[name] = task
	return nil
}

func (t *tasks) named(name string) (Task, error) {
	task, known := t.byName[name]
	if !known {
		return nil, fmt.Errorf("%w: %s", ErrUnknownTask, name)
	}
	return task, nil
}

type periodicWorker struct {
	river.WorkerDefaults[periodicRun]
	tasks *tasks
}

func (w *periodicWorker) Work(ctx context.Context, job *river.Job[periodicRun]) error {
	task, err := w.tasks.named(job.Args.Task)
	if err != nil {
		return err
	}
	return task(ctx)
}

// Every runs task every interval, and once as soon as the queue starts. Only
// the leader among the processes that share the queue schedules the runs, so
// each interval has one run however many processes there are. Register every
// task before Start.
func (q *Queue) Every(name string, interval time.Duration, task Task) error {
	if err := q.tasks.add(name, task); err != nil {
		return err
	}
	q.client.PeriodicJobs().Add(river.NewPeriodicJob(
		river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return periodicRun{Task: name}, nil },
		&river.PeriodicJobOpts{ID: name, RunOnStart: true},
	))
	return nil
}
