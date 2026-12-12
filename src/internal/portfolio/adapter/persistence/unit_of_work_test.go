package persistence_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var errOutboxDown = errors.New("outbox down")

func queueWriter(t *testing.T, db *sql.DB) *outbox.Writer {
	t.Helper()
	mappers, err := outbox.NewMappers(eventmapper.All()...)
	if err != nil {
		t.Fatalf("NewMappers() error = %v", err)
	}
	subscriptions, err := outbox.NewSubscriptions(outbox.NewDomainEventLog(slog.New(slog.DiscardHandler), mappers.EventNames()...))
	if err != nil {
		t.Fatalf("NewSubscriptions() error = %v", err)
	}
	queue, err := outbox.NewQueue(db, subscriptions, outbox.DefaultConfig(slog.New(slog.DiscardHandler)))
	if err != nil {
		t.Fatalf("NewQueue() error = %v", err)
	}
	return queue.Writer(mappers)
}

type failingWriter struct{}

func (failingWriter) Record(context.Context, *sql.Tx, ...outbox.Event) error { return errOutboxDown }

func (s store) rows(t *testing.T, table string) int {
	t.Helper()
	var total int
	if err := s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM `+table).Scan(&total); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return total
}

func openedConnection(investor shared.InvestorID, item string) *connection.Connection {
	return mustID(connection.Open(mustID(connection.NewID(uuid.New())), investor, "mock", item, "Banco Mock", connectedAt))
}

func (s store) addConnection(opened *connection.Connection) func(ctx context.Context, outbox events.Outbox) error {
	return func(ctx context.Context, outbox events.Outbox) error {
		if err := s.connections.Add(ctx, opened); err != nil {
			return err
		}
		outbox.Record(opened.RecordedEvents()...)
		return nil
	}
}

func TestUnitOfWork(t *testing.T) {
	investor := mustID(shared.NewInvestorID(uuid.New()))
	tests := []struct {
		name    string
		writer  func(t *testing.T, db *sql.DB) persistence.EventWriter
		change  func(s store) func(ctx context.Context, outbox events.Outbox) error
		wantErr error
		want    map[string]int
	}{
		{
			name:   "should commit the aggregate together with its envelope and its delivery",
			writer: func(t *testing.T, db *sql.DB) persistence.EventWriter { return queueWriter(t, db) },
			change: func(s store) func(context.Context, events.Outbox) error {
				return s.addConnection(openedConnection(investor, "item-1"))
			},
			want: map[string]int{"portfolio_connections": 1, "outbox_events": 1, "river_job": 1},
		},
		{
			name:   "should leave no aggregate, no envelope and no delivery when a save of the change fails",
			writer: func(t *testing.T, db *sql.DB) persistence.EventWriter { return queueWriter(t, db) },
			change: func(s store) func(context.Context, events.Outbox) error {
				return func(ctx context.Context, outbox events.Outbox) error {
					if err := s.addConnection(openedConnection(investor, "item-1"))(ctx, outbox); err != nil {
						return err
					}
					return s.addConnection(openedConnection(investor, "item-1"))(ctx, outbox)
				}
			},
			wantErr: connection.ErrAlreadyConnected,
			want:    map[string]int{"portfolio_connections": 0, "outbox_events": 0, "river_job": 0},
		},
		{
			name:   "should roll the aggregate back when its events cannot be stored",
			writer: func(*testing.T, *sql.DB) persistence.EventWriter { return failingWriter{} },
			change: func(s store) func(context.Context, events.Outbox) error {
				return s.addConnection(openedConnection(investor, "item-1"))
			},
			wantErr: errOutboxDown,
			want:    map[string]int{"portfolio_connections": 0, "outbox_events": 0, "river_job": 0},
		},
		{
			name:   "should undo the holdings, saved through a transaction of their own, when the change fails",
			writer: func(t *testing.T, db *sql.DB) persistence.EventWriter { return queueWriter(t, db) },
			change: func(s store) func(context.Context, events.Outbox) error {
				return func(ctx context.Context, outbox events.Outbox) error {
					opened := openedConnection(investor, "item-1")
					if err := s.addConnection(opened)(ctx, outbox); err != nil {
						return err
					}
					tracked := mustID(holding.Open(mustID(holding.NewID(uuid.New())), investor, opened.ID(), "cdb-1", "CDB", holding.FixedIncome, shared.BRL))
					tracked.Record(snapshot(december11, 1000))
					holdings := holding.NewHoldings(tracked)
					if err := s.holdings.SaveAll(ctx, holdings); err != nil {
						return err
					}
					outbox.Record(holdings.RecordedEvents()...)
					return errOutboxDown
				}
			},
			wantErr: errOutboxDown,
			want:    map[string]int{"portfolio_connections": 0, "portfolio_holdings": 0, "portfolio_position_snapshots": 0, "outbox_events": 0, "river_job": 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t)
			unitOfWork := persistence.NewUnitOfWork(s.db, tt.writer(t, s.db))

			err := unitOfWork.Run(t.Context(), tt.change(s))

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Run() error = %v, want %v", err, tt.wantErr)
			}
			for table, want := range tt.want {
				if got := s.rows(t, table); got != want {
					t.Errorf("%s rows = %d, want %d", table, got, want)
				}
			}
		})
	}
}
