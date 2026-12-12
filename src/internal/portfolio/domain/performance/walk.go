package performance

import (
	"maps"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// walk values the portfolio day after day, keeping the latest snapshot of each
// holding.
type walk struct {
	holdings  trackedHoldings
	movements movementLog
	values    map[holding.ID]int64
	previous  Point
}

func newWalk(holdings trackedHoldings, movements movementLog) *walk {
	return &walk{holdings: holdings, movements: movements, values: map[holding.ID]int64{}}
}

func (w *walk) open(day shared.Date) Point {
	w.holdings.readOn(day, w.values)
	w.previous = Point{day: day, value: w.total(), growth: shared.OneRate(), index: shared.OneRate()}
	return w.previous
}

func (w *walk) next(day shared.Date) Point {
	before := maps.Clone(w.values)
	w.holdings.readOn(day, w.values)
	flow := w.flowUntil(day, before)
	value := w.total()
	growth := growthOf(w.previous.value, value, flow)
	w.previous = Point{day: day, value: value, flow: flow, growth: growth, index: w.previous.index.Multiply(growth)}
	return w.previous
}

func (w *walk) flowUntil(day shared.Date, before map[holding.ID]int64) int64 {
	from := w.previous.day
	return w.movements.flowBetween(from, day) + w.holdings.appearedOn(day) - w.implicitWithdrawals(from, day, before)
}

// implicitWithdrawals is the previous value of the holdings that dropped to
// zero with no movement taking money out of them in the sub-period. The
// institution stopped reporting the money, and the investor took it: counting
// it as a withdrawal keeps the return from showing a loss of 100%.
func (w *walk) implicitWithdrawals(from, to shared.Date, before map[holding.ID]int64) int64 {
	var total int64
	for id, previousValue := range before {
		total += w.implicitWithdrawal(id, previousValue, from, to)
	}
	return total
}

func (w *walk) implicitWithdrawal(id holding.ID, previousValue int64, from, to shared.Date) int64 {
	if previousValue <= 0 || w.values[id] != 0 || w.movements.tookMoneyOut(id, from, to) {
		return 0
	}
	return previousValue
}

func (w *walk) total() int64 {
	var total int64
	for _, value := range w.values {
		total += value
	}
	return total
}

// growthOf is 1 + r of a sub-period, r = (end - flow) / start - 1. A
// sub-period that starts at zero has no return, so it grows by 1.
func growthOf(start, end, flow int64) shared.Rate {
	if start == 0 {
		return shared.OneRate()
	}
	growth, _ := shared.NewRate(end-flow, start)
	return growth
}
