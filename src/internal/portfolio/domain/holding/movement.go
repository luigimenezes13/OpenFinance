package holding

import (
	"errors"
	"strings"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	ErrMovementReference = errors.New("referência do movimento inválida")
	ErrMovementAmount    = errors.New("o valor do movimento precisa ser positivo")
)

// Movement is money that went into or out of a holding. Amount is always
// positive: the kind says which way it went.
type Movement struct {
	reference  string
	kind       MovementKind
	amount     shared.Money
	occurredAt time.Time
}

func NewMovement(reference string, kind MovementKind, amount shared.Money, occurredAt time.Time) (Movement, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return Movement{}, ErrMovementReference
	}
	if !kind.isKnown() {
		return Movement{}, ErrMovementKind
	}
	if !amount.IsPositive() {
		return Movement{}, ErrMovementAmount
	}
	return Movement{reference: reference, kind: kind, amount: amount, occurredAt: occurredAt}, nil
}

func (m Movement) Reference() string { return m.reference }

func (m Movement) Kind() MovementKind { return m.kind }

func (m Movement) Amount() shared.Money { return m.amount }

func (m Movement) OccurredAt() time.Time { return m.occurredAt }
