package connection

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Memento is the state of a Connection, for the repository to store and load.
// A zero LastSynchronizedAt means never synchronized.
type Memento struct {
	ID                 ID
	Investor           shared.InvestorID
	Provider           string
	ItemReference      string
	InstitutionName    string
	ConnectedAt        time.Time
	LastSynchronizedAt time.Time
}

func (c *Connection) Memento() Memento {
	return Memento{
		ID:                 c.id,
		Investor:           c.investor,
		Provider:           c.provider,
		ItemReference:      c.itemReference,
		InstitutionName:    c.institutionName,
		ConnectedAt:        c.connectedAt,
		LastSynchronizedAt: c.lastSynchronizedAt,
	}
}

// FromMemento brings back a Connection that was stored. It records no event.
func FromMemento(m Memento) *Connection {
	return &Connection{
		id:                 m.ID,
		investor:           m.Investor,
		provider:           m.Provider,
		itemReference:      m.ItemReference,
		institutionName:    m.InstitutionName,
		connectedAt:        m.ConnectedAt,
		lastSynchronizedAt: m.LastSynchronizedAt,
	}
}
