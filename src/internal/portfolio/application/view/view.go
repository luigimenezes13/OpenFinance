// Package view has what the use cases of the portfolio return: plain data,
// so no aggregate leaves the application.
package view

import (
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
)

// Connection has a zero LastSynchronizedAt before the first synchronization.
type Connection struct {
	ID                 uuid.UUID
	Provider           string
	ItemReference      string
	InstitutionName    string
	ConnectedAt        time.Time
	LastSynchronizedAt time.Time
}

func FromConnection(c *connection.Connection) Connection {
	m := c.Memento()
	return Connection{
		ID:                 m.ID.UUID(),
		Provider:           m.Provider,
		ItemReference:      m.ItemReference,
		InstitutionName:    m.InstitutionName,
		ConnectedAt:        m.ConnectedAt,
		LastSynchronizedAt: m.LastSynchronizedAt,
	}
}

// Holding has a zero AsOf when no position was recorded yet.
type Holding struct {
	ID              uuid.UUID
	ConnectionID    uuid.UUID
	InstitutionName string
	Reference       string
	Name            string
	Kind            string
	Currency        string
	AsOf            time.Time
	Gross           int64
	Net             int64
	Taxes           int64
}

func FromHolding(h *holding.Holding, directory holding.InstitutionDirectory) Holding {
	m := h.Memento()
	v := Holding{
		ID:              m.ID.UUID(),
		ConnectionID:    m.Connection.UUID(),
		InstitutionName: directory.InstitutionOf(m.Connection),
		Reference:       m.Reference,
		Name:            m.Name,
		Kind:            m.Kind.Code(),
		Currency:        m.Currency.Code(),
	}
	if m.LatestSnapshot == nil {
		return v
	}
	return withPosition(v, *m.LatestSnapshot)
}

func withPosition(v Holding, snapshot holding.PositionSnapshot) Holding {
	v.AsOf = snapshot.AsOf().Time()
	v.Gross = snapshot.Gross().Cents()
	v.Net = snapshot.Net().Cents()
	v.Taxes = snapshot.Taxes().Cents()
	return v
}

// Subtotal is the net value of a group of holdings in one currency.
type Subtotal struct {
	Label    string
	Currency string
	Net      int64
}

func FromSubtotals(subtotals holding.Subtotals) []Subtotal {
	out := []Subtotal{}
	subtotals.Each(func(s holding.Subtotal) {
		out = append(out, Subtotal{Label: s.Label(), Currency: s.Net().Currency().Code(), Net: s.Net().Cents()})
	})
	return out
}
