package holding

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Memento is the state of a Holding, for the repository to store and load.
// MovementReferences are the movements already stored. PendingMovements are the
// ones registered since the holding was loaded, which the repository stores.
type Memento struct {
	ID                 ID
	Investor           shared.InvestorID
	Connection         connection.ID
	Reference          string
	Name               string
	Kind               Kind
	Currency           shared.Currency
	Status             Status
	LatestSnapshot     *PositionSnapshot
	MovementReferences []string
	PendingMovements   []Movement
}

func (h *Holding) Memento() Memento {
	return Memento{
		ID:                 h.id,
		Investor:           h.investor,
		Connection:         h.connection,
		Reference:          h.reference,
		Name:               h.name,
		Kind:               h.kind,
		Currency:           h.currency,
		Status:             h.status,
		LatestSnapshot:     h.latest,
		MovementReferences: h.stored,
		PendingMovements:   h.pending,
	}
}

// FromMemento brings back a Holding that was stored. It records no event.
func FromMemento(m Memento) *Holding {
	h := &Holding{
		id:             m.ID,
		investor:       m.Investor,
		connection:     m.Connection,
		reference:      m.Reference,
		name:           m.Name,
		kind:           m.Kind,
		currency:       m.Currency,
		status:         m.Status,
		latest:         m.LatestSnapshot,
		knownMovements: map[string]bool{},
		stored:         m.MovementReferences,
		pending:        m.PendingMovements,
	}
	for _, reference := range m.MovementReferences {
		h.knownMovements[reference] = true
	}
	for _, movement := range m.PendingMovements {
		h.knownMovements[movement.reference] = true
	}
	return h
}
