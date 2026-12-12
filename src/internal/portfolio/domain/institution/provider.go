// Package institution is what a financial institution reports about the
// investments of a connection.
package institution

import (
	"context"
	"errors"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	ErrConsentExpired      = errors.New("o consentimento expirou, conecte a instituição de novo")
	ErrProviderUnavailable = errors.New("a instituição não respondeu, tente de novo mais tarde")
	ErrItemNotFound        = errors.New("o provedor não conhece este item_id")
)

// Provider reads investments through Open Finance. Every method returns
// ErrConsentExpired when the investor has to connect again,
// ErrProviderUnavailable when trying later can work, and ErrItemNotFound for an
// item the provider does not know.
type Provider interface {
	// Name is the provider that a connection opened through it keeps.
	Name() string
	Institution(ctx context.Context, itemReference string) (ReportedInstitution, error)
	Holdings(ctx context.Context, itemReference string) ([]ReportedHolding, error)
	// Movements returns the movements since then. A zero since means all.
	Movements(ctx context.Context, holdingReference string, since time.Time) ([]ReportedMovement, error)
}

type ReportedInstitution struct {
	Name string
}

// ReportedHolding is a holding as the institution reports it at AsOf.
type ReportedHolding struct {
	Reference string
	Name      string
	Kind      holding.Kind
	Currency  shared.Currency
	Status    ReportedStatus
	AsOf      time.Time
	Gross     shared.Money
	Net       shared.Money
	Taxes     shared.Money
}

// ReportedMovement is a movement as the institution reports it. Amount is
// positive: Kind says which way the money went.
type ReportedMovement struct {
	Reference  string
	Kind       holding.MovementKind
	Amount     shared.Money
	OccurredAt time.Time
}
