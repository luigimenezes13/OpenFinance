package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

var errWorkFailed = errors.New("work failed")

func TestInTransaction(t *testing.T) {
	tests := []struct {
		name string
		work func(db *sql.DB) func(ctx context.Context, tx *sql.Tx) error
		want int
	}{
		{"should commit the writes when the work returns nil", func(db *sql.DB) func(context.Context, *sql.Tx) error {
			return func(ctx context.Context, _ *sql.Tx) error { return write(ctx, db, "first") }
		}, 1},
		{"should roll back every write when the work fails", func(db *sql.DB) func(context.Context, *sql.Tx) error {
			return func(ctx context.Context, _ *sql.Tx) error { return errors.Join(write(ctx, db, "first"), errWorkFailed) }
		}, 0},
		{"should join the transaction the context carries, so its failure undoes the inner writes", func(db *sql.DB) func(context.Context, *sql.Tx) error {
			return func(ctx context.Context, _ *sql.Tx) error {
				inner := postgres.InTransaction(ctx, db, func(ctx context.Context, _ *sql.Tx) error { return write(ctx, db, "inner") })
				return errors.Join(inner, errWorkFailed)
			}
		}, 0},
		{"should write through the transaction it hands to the work", func(db *sql.DB) func(context.Context, *sql.Tx) error {
			return func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `INSERT INTO probe (label) VALUES ('first')`)
				return err
			}
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := probeDatabase(t)

			postgres.InTransaction(t.Context(), db, tt.work(db))

			if got := count(t, db); got != tt.want {
				t.Errorf("rows = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestUsing(t *testing.T) {
	t.Run("should write through the pool when the context carries no transaction", func(t *testing.T) {
		db := probeDatabase(t)

		if err := write(t.Context(), db, "first"); err != nil {
			t.Fatalf("write() error = %v", err)
		}

		if got := count(t, db); got != 1 {
			t.Errorf("rows = %d, want 1", got)
		}
	})
}

func probeDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db := postgrestest.NewEmpty(t)
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE probe (label text NOT NULL)`); err != nil {
		t.Fatalf("create probe: %v", err)
	}
	return db
}

func write(ctx context.Context, db *sql.DB, label string) error {
	_, err := postgres.Using(ctx, db).ExecContext(ctx, `INSERT INTO probe (label) VALUES ($1)`, label)
	return err
}

func count(t *testing.T, db *sql.DB) int {
	t.Helper()
	var rows int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM probe`).Scan(&rows); err != nil {
		t.Fatalf("count probe: %v", err)
	}
	return rows
}
