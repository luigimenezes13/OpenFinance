package holding

import (
	"context"
	"errors"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var ErrConflict = errors.New("outra sincronização desta conexão terminou antes, tente de novo")

type Repository interface {
	ByConnection(ctx context.Context, connection connection.ID) (Holdings, error)
	ByInvestor(ctx context.Context, investor shared.InvestorID) (Holdings, error)
	// SaveAll stores every holding with its latest snapshot and its pending
	// movements, all or nothing. A holding opened by another synchronization
	// at the same time is ErrConflict.
	SaveAll(ctx context.Context, holdings Holdings) error
}

// History reads what the holdings of an investor recorded over a period.
type History interface {
	Positions(ctx context.Context, investor shared.InvestorID, period shared.DateRange) ([]RecordedPosition, error)
	Movements(ctx context.Context, investor shared.InvestorID, period shared.DateRange) ([]RecordedMovement, error)
}

// RecordedPosition is a snapshot that a holding recorded.
type RecordedPosition struct {
	Holding  ID
	Snapshot PositionSnapshot
}

// RecordedMovement is a movement that a holding registered.
type RecordedMovement struct {
	Holding  ID
	Movement Movement
}
