package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

// Querier is what a repository reads and writes through: the pool, or the
// transaction a use case opened.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type transactionKey struct{}

// Using returns the transaction ctx carries, or db when it carries none, so a
// write joins the transaction of the use case that runs it. A *sql.Tx is not
// safe for concurrent use: a ctx that carries one must not fan out.
func Using(ctx context.Context, db *sql.DB) Querier {
	tx, open := transactionOf(ctx)
	if open {
		return tx
	}
	return db
}

// InTransaction runs work in one transaction, committed only when work
// returns nil. When ctx already carries a transaction, work joins it, and the
// outer caller decides the commit.
func InTransaction(ctx context.Context, db *sql.DB, work func(ctx context.Context, tx *sql.Tx) error) error {
	tx, open := transactionOf(ctx)
	if open {
		return work(ctx, tx)
	}
	return inNewTransaction(ctx, db, work)
}

func inNewTransaction(ctx context.Context, db *sql.DB, work func(ctx context.Context, tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()
	if err := work(context.WithValue(ctx, transactionKey{}, tx), tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func transactionOf(ctx context.Context) (*sql.Tx, bool) {
	tx, open := ctx.Value(transactionKey{}).(*sql.Tx)
	return tx, open
}
