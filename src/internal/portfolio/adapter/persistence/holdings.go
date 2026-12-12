package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

type Holdings struct {
	db *sql.DB
}

func NewHoldings(db *sql.DB) *Holdings {
	return &Holdings{db: db}
}

func (r *Holdings) ByConnection(ctx context.Context, id connection.ID) (holding.Holdings, error) {
	return r.where(ctx, "h.connection_id", id.UUID())
}

func (r *Holdings) ByInvestor(ctx context.Context, investor shared.InvestorID) (holding.Holdings, error) {
	return r.where(ctx, "h.investor_id", investor.UUID())
}

func (r *Holdings) where(ctx context.Context, column string, value uuid.UUID) (holding.Holdings, error) {
	mementos, err := r.mementos(ctx, column, value)
	if err != nil {
		return holding.Holdings{}, fmt.Errorf("select holdings: %w", err)
	}
	references, err := r.movementReferences(ctx, column, value)
	if err != nil {
		return holding.Holdings{}, fmt.Errorf("select movement references: %w", err)
	}
	loaded := make([]*holding.Holding, len(mementos))
	for i, m := range mementos {
		m.MovementReferences = references[m.ID.UUID()]
		loaded[i] = holding.FromMemento(m)
	}
	return holding.NewHoldings(loaded...), nil
}

func (r *Holdings) mementos(ctx context.Context, column string, value uuid.UUID) ([]holding.Memento, error) {
	rows, err := postgres.Using(ctx, r.db).QueryContext(ctx, `
		SELECT h.id, h.investor_id, h.connection_id, h.reference, h.name, h.kind, h.currency, h.status,
			s.as_of, s.gross_amount, s.net_amount, s.taxes_amount
		FROM portfolio_holdings h
		JOIN portfolio_connections c ON c.id = h.connection_id
		LEFT JOIN LATERAL (
			SELECT as_of, gross_amount, net_amount, taxes_amount FROM portfolio_position_snapshots
			WHERE holding_id = h.id ORDER BY as_of DESC LIMIT 1
		) s ON true
		WHERE `+column+` = $1
		ORDER BY c.connected_at, c.id, h.name, h.id`, value)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanHolding)
}

func (r *Holdings) movementReferences(ctx context.Context, column string, value uuid.UUID) (map[uuid.UUID][]string, error) {
	rows, err := postgres.Using(ctx, r.db).QueryContext(ctx, `
		SELECT m.holding_id, m.reference
		FROM portfolio_movements m JOIN portfolio_holdings h ON h.id = m.holding_id
		WHERE `+column+` = $1
		ORDER BY m.holding_id, m.reference`, value)
	if err != nil {
		return nil, err
	}
	pairs, err := collect(rows, scanReference)
	if err != nil {
		return nil, err
	}
	references := map[uuid.UUID][]string{}
	for _, pair := range pairs {
		references[pair.holding] = append(references[pair.holding], pair.reference)
	}
	return references, nil
}

type movementReference struct {
	holding   uuid.UUID
	reference string
}

func scanReference(scan func(...any) error) (movementReference, error) {
	var pair movementReference
	return pair, scan(&pair.holding, &pair.reference)
}

func (r *Holdings) SaveAll(ctx context.Context, holdings holding.Holdings) error {
	var mementos []holding.Memento
	holdings.Each(func(h *holding.Holding) { mementos = append(mementos, h.Memento()) })

	return postgres.InTransaction(ctx, r.db, func(ctx context.Context, tx *sql.Tx) error {
		return saveHoldings(ctx, tx, mementos)
	})
}

func saveHoldings(ctx context.Context, tx *sql.Tx, mementos []holding.Memento) error {
	for _, m := range mementos {
		if err := saveHolding(ctx, tx, m); err != nil {
			return err
		}
	}
	return nil
}

func saveHolding(ctx context.Context, tx *sql.Tx, m holding.Memento) error {
	if err := upsertHolding(ctx, tx, m); err != nil {
		return err
	}
	if err := saveSnapshot(ctx, tx, m); err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	return saveMovements(ctx, tx, m)
}

func upsertHolding(ctx context.Context, tx *sql.Tx, m holding.Memento) error {
	updated, err := tx.ExecContext(ctx, `UPDATE portfolio_holdings SET name = $2, status = $3 WHERE id = $1`,
		m.ID.UUID(), m.Name, m.Status.Code())
	if err != nil {
		return fmt.Errorf("update holding: %w", err)
	}
	if requireOneRow(updated, holding.ErrConflict) == nil {
		return nil
	}
	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO portfolio_holdings (id, connection_id, investor_id, reference, name, kind, currency, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT DO NOTHING`,
		m.ID.UUID(), m.Connection.UUID(), m.Investor.UUID(), m.Reference, m.Name, m.Kind.Code(), m.Currency.Code(), m.Status.Code())
	if err != nil {
		return fmt.Errorf("insert holding: %w", err)
	}
	return requireOneRow(inserted, holding.ErrConflict)
}

func saveSnapshot(ctx context.Context, tx *sql.Tx, m holding.Memento) error {
	if m.LatestSnapshot == nil {
		return nil
	}
	s := *m.LatestSnapshot
	_, err := tx.ExecContext(ctx, `
		INSERT INTO portfolio_position_snapshots (holding_id, as_of, gross_amount, net_amount, taxes_amount)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (holding_id, as_of) DO UPDATE
		SET gross_amount = EXCLUDED.gross_amount, net_amount = EXCLUDED.net_amount, taxes_amount = EXCLUDED.taxes_amount`,
		m.ID.UUID(), s.AsOf().Time(), s.Gross().Cents(), s.Net().Cents(), s.Taxes().Cents())
	return err
}

func saveMovements(ctx context.Context, tx *sql.Tx, m holding.Memento) error {
	for _, movement := range m.PendingMovements {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO portfolio_movements (id, holding_id, reference, kind, amount, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (holding_id, reference) DO NOTHING`,
			uuid.New(), m.ID.UUID(), movement.Reference(), movement.Kind().Code(), movement.Amount().Cents(), movement.OccurredAt())
		if err != nil {
			return fmt.Errorf("insert movement: %w", err)
		}
	}
	return nil
}
