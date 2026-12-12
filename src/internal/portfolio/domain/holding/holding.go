// Package holding is an investment of an investor in an institution: its
// latest position and the movements of money.
package holding

import (
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var (
	ErrReference = errors.New("referência da posição inválida")
	ErrName      = errors.New("nome da posição inválido")
)

type ID = shared.TypedID[Holding]

func NewID(value uuid.UUID) (ID, error) {
	return shared.NewTypedID[Holding](value)
}

// Holding is the aggregate root of one investment. It keeps only the latest
// snapshot in memory: the history of snapshots and movements is read through
// History.
type Holding struct {
	id             ID
	investor       shared.InvestorID
	connection     connection.ID
	reference      string
	name           string
	kind           Kind
	currency       shared.Currency
	status         Status
	latest         *PositionSnapshot
	knownMovements map[string]bool
	stored         []string
	pending        []Movement
	recorder       events.Recorder
}

func Open(id ID, investor shared.InvestorID, connectionID connection.ID, reference, name string, kind Kind, currency shared.Currency) (*Holding, error) {
	if id == (ID{}) || investor == (shared.InvestorID{}) || connectionID == (connection.ID{}) {
		return nil, shared.ErrIdentity
	}
	h := &Holding{
		id:             id,
		investor:       investor,
		connection:     connectionID,
		reference:      strings.TrimSpace(reference),
		name:           strings.TrimSpace(name),
		kind:           kind,
		currency:       currency,
		status:         Active,
		knownMovements: map[string]bool{},
	}
	return h, h.requireDescription()
}

func (h *Holding) requireDescription() error {
	if h.reference == "" {
		return ErrReference
	}
	if h.name == "" {
		return ErrName
	}
	if !h.kind.isKnown() {
		return ErrKind
	}
	if _, err := shared.NewMoney(0, h.currency); err != nil {
		return err
	}
	return nil
}

// Record keeps snapshot as the latest position, one per day: a snapshot of the
// same day replaces the latest, and an older one or the same one again is
// ignored. A withdrawn holding ignores every snapshot, because the institution
// does not bring back a holding that was withdrawn in full.
func (h *Holding) Record(snapshot PositionSnapshot) error {
	if snapshot.Currency() != h.currency {
		return shared.ErrCurrencyMismatch
	}
	if !h.accepts(snapshot) {
		return nil
	}
	h.keep(snapshot)
	return nil
}

func (h *Holding) accepts(snapshot PositionSnapshot) bool {
	if h.IsWithdrawn() {
		return false
	}
	if h.latest == nil {
		return true
	}
	return !snapshot.asOf.Before(h.latest.asOf) && !snapshot.equals(*h.latest)
}

func (h *Holding) keep(snapshot PositionSnapshot) {
	h.latest = &snapshot
	h.recorder.Record(PositionRecorded{holding: h.id, investor: h.investor, snapshot: snapshot})
}

// Register keeps a new movement. A movement whose reference the holding already
// has is ignored, so reading the same movements again changes nothing.
func (h *Holding) Register(movement Movement) error {
	if !movement.amount.IsIn(h.currency) {
		return shared.ErrCurrencyMismatch
	}
	if h.knownMovements[movement.reference] {
		return nil
	}
	h.knownMovements[movement.reference] = true
	h.pending = append(h.pending, movement)
	h.recorder.Record(MovementRegistered{holding: h.id, investor: h.investor, movement: movement})
	return nil
}

// Withdraw ends the holding, when the institution reports it was withdrawn in
// full. The final snapshot is worth zero, on the given day or on the day of
// the latest snapshot, whichever is later.
func (h *Holding) Withdraw(on shared.Date) {
	if h.IsWithdrawn() {
		return
	}
	h.keep(emptyPosition(h.finalDay(on), h.currency))
	h.status = Withdrawn
}

func (h *Holding) finalDay(on shared.Date) shared.Date {
	if h.latest == nil || h.latest.asOf.Before(on) {
		return on
	}
	return h.latest.asOf
}

func (h *Holding) IsWithdrawn() bool { return h.status == Withdrawn }

func (h *Holding) ID() ID { return h.id }

func (h *Holding) Reference() string { return h.reference }

func (h *Holding) RecordedEvents() []events.Event { return h.recorder.Pull() }
