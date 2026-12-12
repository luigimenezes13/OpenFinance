// Package connection is the consent of an investor in an institution.
package connection

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var (
	ErrItemReference    = errors.New("item_id inválido")
	ErrProvider         = errors.New("provedor inválido")
	ErrInstitutionName  = errors.New("nome da instituição inválido")
	ErrNotFound         = errors.New("conexão não encontrada")
	ErrAlreadyConnected = errors.New("este item já está conectado")
	ErrProviderMismatch = errors.New("a conexão é de outro provedor")
)

type ID = shared.TypedID[Connection]

func NewID(value uuid.UUID) (ID, error) {
	return shared.NewTypedID[Connection](value)
}

// Connection is the aggregate root of the consent of an investor in an
// institution. In Pluggy it is an item.
type Connection struct {
	id                 ID
	investor           shared.InvestorID
	provider           string
	itemReference      string
	institutionName    string
	connectedAt        time.Time
	lastSynchronizedAt time.Time
	recorder           events.Recorder
}

func Open(id ID, investor shared.InvestorID, provider, itemReference, institutionName string, now time.Time) (*Connection, error) {
	if err := requireIdentities(id, investor); err != nil {
		return nil, err
	}
	c := &Connection{
		id:              id,
		investor:        investor,
		provider:        strings.TrimSpace(provider),
		itemReference:   strings.TrimSpace(itemReference),
		institutionName: strings.TrimSpace(institutionName),
		connectedAt:     now,
	}
	if err := c.requireDescription(); err != nil {
		return nil, err
	}
	c.recorder.Record(InstitutionConnected{connection: id, investor: investor, provider: c.provider, institutionName: c.institutionName, occurredAt: now})
	return c, nil
}

func requireIdentities(id ID, investor shared.InvestorID) error {
	if id == (ID{}) || investor == (shared.InvestorID{}) {
		return shared.ErrIdentity
	}
	return nil
}

func (c *Connection) requireDescription() error {
	if c.itemReference == "" {
		return ErrItemReference
	}
	if c.provider == "" {
		return ErrProvider
	}
	if c.institutionName == "" {
		return ErrInstitutionName
	}
	return nil
}

// MarkSynchronized moves the last synchronization to at. It never moves back,
// so a slow synchronization that ends after a newer one changes nothing.
func (c *Connection) MarkSynchronized(at time.Time) {
	if at.Before(c.lastSynchronizedAt) {
		return
	}
	c.lastSynchronizedAt = at
}

// MovementsSince is where the next synchronization starts reading movements: the
// start of the day of the last one, or the zero time before the first. Reading
// that day again is safe, because a holding ignores a movement it already has.
func (c *Connection) MovementsSince() time.Time {
	if c.lastSynchronizedAt.IsZero() {
		return time.Time{}
	}
	return shared.DateOf(c.lastSynchronizedAt).Time()
}

func (c *Connection) BelongsTo(investor shared.InvestorID) bool { return c.investor == investor }

func (c *Connection) IsServedBy(provider string) bool { return c.provider == provider }

func (c *Connection) ID() ID { return c.id }

func (c *Connection) ItemReference() string { return c.itemReference }

func (c *Connection) InstitutionName() string { return c.institutionName }

func (c *Connection) RecordedEvents() []events.Event { return c.recorder.Pull() }
