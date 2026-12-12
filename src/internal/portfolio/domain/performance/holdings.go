package performance

import (
	"maps"
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type firstSnapshot struct {
	day   shared.Date
	value int64
}

// trackedHoldings are the snapshots of the holdings in reais. A holding in
// another currency is only counted, because the portfolio does not convert
// currencies.
type trackedHoldings struct {
	first   map[holding.ID]firstSnapshot
	byDay   map[shared.Date]map[holding.ID]int64
	leftOut map[holding.ID]bool
}

func trackHoldings(positions []holding.RecordedPosition) trackedHoldings {
	tracked := trackedHoldings{first: map[holding.ID]firstSnapshot{}, byDay: map[shared.Date]map[holding.ID]int64{}, leftOut: map[holding.ID]bool{}}
	for _, recorded := range positions {
		tracked.include(recorded)
	}
	return tracked
}

func (t trackedHoldings) include(recorded holding.RecordedPosition) {
	if recorded.Snapshot.Currency() != shared.BRL {
		t.leftOut[recorded.Holding] = true
		return
	}
	snapshot := firstSnapshot{day: recorded.Snapshot.AsOf(), value: recorded.Snapshot.Net().Cents()}
	t.keepOn(snapshot.day)[recorded.Holding] = snapshot.value
	t.keepFirst(recorded.Holding, snapshot)
}

func (t trackedHoldings) keepOn(day shared.Date) map[holding.ID]int64 {
	if t.byDay[day] == nil {
		t.byDay[day] = map[holding.ID]int64{}
	}
	return t.byDay[day]
}

func (t trackedHoldings) keepFirst(id holding.ID, snapshot firstSnapshot) {
	known, found := t.first[id]
	if found && !snapshot.day.Before(known.day) {
		return
	}
	t.first[id] = snapshot
}

func (t trackedHoldings) valuationDays() []shared.Date {
	return slices.SortedFunc(maps.Keys(t.byDay), func(a, b shared.Date) int { return a.Time().Compare(b.Time()) })
}

func (t trackedHoldings) isTracked(id holding.ID) bool {
	_, found := t.first[id]
	return found
}

func (t trackedHoldings) firstDayOf(id holding.ID) shared.Date {
	return t.first[id].day
}

// appearedOn is the value of the holdings whose first snapshot is on day.
func (t trackedHoldings) appearedOn(day shared.Date) int64 {
	var total int64
	for _, snapshot := range t.first {
		total += snapshot.valueIfOn(day)
	}
	return total
}

func (s firstSnapshot) valueIfOn(day shared.Date) int64 {
	if !s.day.Equal(day) {
		return 0
	}
	return s.value
}

func (t trackedHoldings) readOn(day shared.Date, values map[holding.ID]int64) {
	maps.Copy(values, t.byDay[day])
}
