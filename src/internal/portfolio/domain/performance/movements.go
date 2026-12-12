package performance

import (
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type countedMovement struct {
	holding holding.ID
	day     shared.Date
	flow    int64
}

func (m countedMovement) isBetween(from, to shared.Date) bool {
	return m.day.After(from) && !m.day.After(to)
}

func (m countedMovement) takesMoneyOut() bool { return m.flow < 0 }

// movementLog keeps the movements that are flows of the portfolio. A movement
// on or before the first snapshot of its holding is left out, because that
// snapshot already has it inside.
type movementLog struct {
	counted []countedMovement
}

func newMovementLog(recorded []holding.RecordedMovement, holdings trackedHoldings) movementLog {
	var log movementLog
	for _, movement := range recorded {
		log.include(movement, holdings)
	}
	return log
}

func (l *movementLog) include(recorded holding.RecordedMovement, holdings trackedHoldings) {
	if !holdings.isTracked(recorded.Holding) {
		return
	}
	day := shared.DateOf(recorded.Movement.OccurredAt().UTC())
	if !day.After(holdings.firstDayOf(recorded.Holding)) {
		return
	}
	flow := int64(recorded.Movement.Kind().FlowSign()) * recorded.Movement.Amount().Cents()
	l.counted = append(l.counted, countedMovement{holding: recorded.Holding, day: day, flow: flow})
}

func (l movementLog) flowBetween(from, to shared.Date) int64 {
	var total int64
	for _, movement := range l.between(from, to) {
		total += movement.flow
	}
	return total
}

func (l movementLog) tookMoneyOut(id holding.ID, from, to shared.Date) bool {
	return slices.ContainsFunc(l.between(from, to), func(movement countedMovement) bool {
		return movement.holding == id && movement.takesMoneyOut()
	})
}

func (l movementLog) between(from, to shared.Date) []countedMovement {
	var found []countedMovement
	for _, movement := range l.counted {
		if movement.isBetween(from, to) {
			found = append(found, movement)
		}
	}
	return found
}
