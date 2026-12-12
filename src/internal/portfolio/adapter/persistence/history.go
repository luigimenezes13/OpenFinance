package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// History reads the days of a period in UTC.
type History struct {
	db *sql.DB
}

func NewHistory(db *sql.DB) *History {
	return &History{db: db}
}

func (r *History) Positions(ctx context.Context, investor shared.InvestorID, period shared.DateRange) ([]holding.RecordedPosition, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT s.holding_id, h.currency, s.as_of, s.gross_amount, s.net_amount, s.taxes_amount
		FROM portfolio_position_snapshots s JOIN portfolio_holdings h ON h.id = s.holding_id
		WHERE h.investor_id = $1 AND s.as_of BETWEEN $2 AND $3
		ORDER BY s.as_of, s.holding_id`,
		investor.UUID(), period.From().Time(), period.To().Time())
	if err != nil {
		return nil, fmt.Errorf("select positions: %w", err)
	}
	return collect(rows, scanPosition)
}

func (r *History) Movements(ctx context.Context, investor shared.InvestorID, period shared.DateRange) ([]holding.RecordedMovement, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.holding_id, h.currency, m.reference, m.kind, m.amount, m.occurred_at
		FROM portfolio_movements m JOIN portfolio_holdings h ON h.id = m.holding_id
		WHERE h.investor_id = $1 AND m.occurred_at >= $2 AND m.occurred_at < $3
		ORDER BY m.occurred_at, m.holding_id, m.reference`,
		investor.UUID(), period.From().Time(), period.To().Time().AddDate(0, 0, 1))
	if err != nil {
		return nil, fmt.Errorf("select movements: %w", err)
	}
	return collect(rows, scanMovement)
}

func scanPosition(scan func(...any) error) (holding.RecordedPosition, error) {
	var (
		id                uuid.UUID
		currencyCode      string
		asOf              time.Time
		gross, net, taxes int64
	)
	if err := scan(&id, &currencyCode, &asOf, &gross, &net, &taxes); err != nil {
		return holding.RecordedPosition{}, err
	}
	holdingID, currency, err := identify(id, currencyCode)
	if err != nil {
		return holding.RecordedPosition{}, err
	}
	snapshot, err := positionSnapshot(currency, asOf, gross, net, taxes)
	return holding.RecordedPosition{Holding: holdingID, Snapshot: snapshot}, err
}

func scanMovement(scan func(...any) error) (holding.RecordedMovement, error) {
	var (
		id                            uuid.UUID
		currencyCode, reference, kind string
		amount                        int64
		occurredAt                    time.Time
	)
	if err := scan(&id, &currencyCode, &reference, &kind, &amount, &occurredAt); err != nil {
		return holding.RecordedMovement{}, err
	}
	holdingID, currency, err := identify(id, currencyCode)
	if err != nil {
		return holding.RecordedMovement{}, err
	}
	movementKind, err := holding.ParseMovementKind(kind)
	if err != nil {
		return holding.RecordedMovement{}, err
	}
	movement, err := holding.NewMovement(reference, movementKind, cents(amount, currency), occurredAt)
	return holding.RecordedMovement{Holding: holdingID, Movement: movement}, err
}

func identify(id uuid.UUID, currencyCode string) (holding.ID, shared.Currency, error) {
	holdingID, err := holding.NewID(id)
	if err != nil {
		return holding.ID{}, shared.Currency{}, err
	}
	currency, err := shared.ParseCurrency(currencyCode)
	return holdingID, currency, err
}
