// Package persistence stores the portfolio in Postgres.
package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

type Connections struct {
	db *sql.DB
}

func NewConnections(db *sql.DB) *Connections {
	return &Connections{db: db}
}

func (r *Connections) Add(ctx context.Context, c *connection.Connection) error {
	m := c.Memento()
	result, err := postgres.Using(ctx, r.db).ExecContext(ctx, `
		INSERT INTO portfolio_connections (id, investor_id, provider, item_reference, institution_name, connected_at, last_synchronized_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (provider, item_reference) DO NOTHING`,
		m.ID.UUID(), m.Investor.UUID(), m.Provider, m.ItemReference, m.InstitutionName, m.ConnectedAt, nullTime(m.LastSynchronizedAt))
	if err != nil {
		return fmt.Errorf("insert connection: %w", err)
	}
	return requireOneRow(result, connection.ErrAlreadyConnected)
}

func (r *Connections) Save(ctx context.Context, c *connection.Connection) error {
	m := c.Memento()
	_, err := postgres.Using(ctx, r.db).ExecContext(ctx, `
		UPDATE portfolio_connections SET last_synchronized_at = GREATEST(last_synchronized_at, $2)
		WHERE id = $1`, m.ID.UUID(), nullTime(m.LastSynchronizedAt))
	if err != nil {
		return fmt.Errorf("update connection: %w", err)
	}
	return nil
}

const selectConnection = `
	SELECT id, investor_id, provider, item_reference, institution_name, connected_at, last_synchronized_at
	FROM portfolio_connections `

func (r *Connections) ByID(ctx context.Context, id connection.ID) (*connection.Connection, error) {
	found, err := scanConnection(postgres.Using(ctx, r.db).QueryRowContext(ctx, selectConnection+`WHERE id = $1`, id.UUID()).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, connection.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("select connection: %w", err)
	}
	return found, nil
}

func (r *Connections) ByInvestor(ctx context.Context, investor shared.InvestorID) (connection.Connections, error) {
	rows, err := postgres.Using(ctx, r.db).QueryContext(ctx, selectConnection+`WHERE investor_id = $1 ORDER BY connected_at, id`, investor.UUID())
	if err != nil {
		return connection.Connections{}, fmt.Errorf("select connections: %w", err)
	}
	found, err := collect(rows, scanConnection)
	if err != nil {
		return connection.Connections{}, fmt.Errorf("select connections: %w", err)
	}
	return connection.NewConnections(found...), nil
}

func scanConnection(scan func(...any) error) (*connection.Connection, error) {
	var row struct {
		id, investor       uuid.UUID
		lastSynchronizedAt sql.NullTime
	}
	var m connection.Memento
	err := scan(&row.id, &row.investor, &m.Provider, &m.ItemReference, &m.InstitutionName, &m.ConnectedAt, &row.lastSynchronizedAt)
	if err != nil {
		return nil, err
	}
	m.LastSynchronizedAt = row.lastSynchronizedAt.Time
	m.ID, err = connection.NewID(row.id)
	if err != nil {
		return nil, err
	}
	m.Investor, err = shared.NewInvestorID(row.investor)
	if err != nil {
		return nil, err
	}
	return connection.FromMemento(m), nil
}
