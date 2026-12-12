package holding

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// PositionRecorded occurred on the day of the snapshot.
type PositionRecorded struct {
	holding  ID
	investor shared.InvestorID
	snapshot PositionSnapshot
}

func (e PositionRecorded) Name() string { return "PositionRecorded" }

func (e PositionRecorded) OccurredAt() time.Time { return e.snapshot.asOf.Time() }

func (e PositionRecorded) Holding() ID { return e.holding }

func (e PositionRecorded) Investor() shared.InvestorID { return e.investor }

func (e PositionRecorded) Snapshot() PositionSnapshot { return e.snapshot }

// MovementRegistered occurred when the money moved.
type MovementRegistered struct {
	holding  ID
	investor shared.InvestorID
	movement Movement
}

func (e MovementRegistered) Name() string { return "MovementRegistered" }

func (e MovementRegistered) OccurredAt() time.Time { return e.movement.occurredAt }

func (e MovementRegistered) Holding() ID { return e.holding }

func (e MovementRegistered) Investor() shared.InvestorID { return e.investor }

func (e MovementRegistered) Movement() Movement { return e.movement }
