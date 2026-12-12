package persistence

import (
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type holdingRow struct {
	id, investor, connection uuid.UUID
	reference, name          string
	kind, currency, status   string
	asOf                     sql.NullTime
	gross, net, taxes        sql.NullInt64
}

func scanHolding(scan func(...any) error) (holding.Memento, error) {
	var row holdingRow
	err := scan(&row.id, &row.investor, &row.connection, &row.reference, &row.name, &row.kind, &row.currency, &row.status,
		&row.asOf, &row.gross, &row.net, &row.taxes)
	if err != nil {
		return holding.Memento{}, err
	}
	return row.memento()
}

func (row holdingRow) memento() (holding.Memento, error) {
	m := holding.Memento{Reference: row.reference, Name: row.name}
	var err error
	steps := []func() error{
		func() error { m.ID, err = holding.NewID(row.id); return err },
		func() error { m.Investor, err = shared.NewInvestorID(row.investor); return err },
		func() error { m.Connection, err = connection.NewID(row.connection); return err },
		func() error { m.Kind, err = holding.ParseKind(row.kind); return err },
		func() error { m.Currency, err = shared.ParseCurrency(row.currency); return err },
		func() error { m.Status, err = holding.ParseStatus(row.status); return err },
		func() error { m.LatestSnapshot, err = row.snapshot(m.Currency); return err },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return holding.Memento{}, err
		}
	}
	return m, nil
}

func (row holdingRow) snapshot(currency shared.Currency) (*holding.PositionSnapshot, error) {
	if !row.asOf.Valid {
		return nil, nil
	}
	s, err := positionSnapshot(currency, row.asOf.Time, row.gross.Int64, row.net.Int64, row.taxes.Int64)
	return &s, err
}

func positionSnapshot(currency shared.Currency, asOf time.Time, gross, net, taxes int64) (holding.PositionSnapshot, error) {
	return holding.NewPositionSnapshot(shared.DateOf(asOf), cents(gross, currency), cents(net, currency), cents(taxes, currency))
}

func cents(amount int64, currency shared.Currency) shared.Money {
	money, _ := shared.NewMoney(amount, currency)
	return money
}
