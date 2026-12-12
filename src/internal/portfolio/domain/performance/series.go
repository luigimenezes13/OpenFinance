package performance

import (
	"sort"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Point is the portfolio in reais on a valuation day: its value, the flow of
// the sub-period that ends on the day, and its index.
type Point struct {
	day    shared.Date
	value  int64
	flow   int64
	growth shared.Rate
	index  shared.Rate
}

func (p Point) Day() shared.Date { return p.day }

func (p Point) Value() shared.Money { return shared.BRL.Cents(p.value) }

func (p Point) Flow() shared.Money { return shared.BRL.Cents(p.flow) }

// Index is the quota of the portfolio: 1 on the first tracked day, and since
// then compounded by the return of every sub-period.
func (p Point) Index() shared.Rate { return p.index }

// Series is the portfolio of an investor on every valuation day, a day on
// which some holding in reais has a snapshot, from the first one on.
type Series struct {
	points          []Point
	holdingsLeftOut int
}

func Track(positions []holding.RecordedPosition, movements []holding.RecordedMovement) (Series, error) {
	holdings := trackHoldings(positions)
	days := holdings.valuationDays()
	if len(days) == 0 {
		return Series{}, ErrNotTracked
	}
	walk := newWalk(holdings, newMovementLog(movements, holdings))
	points := []Point{walk.open(days[0])}
	for _, day := range days[1:] {
		points = append(points, walk.next(day))
	}
	return Series{points: points, holdingsLeftOut: len(holdings.leftOut)}, nil
}

func (s Series) TrackedSince() shared.Date { return s.points[0].day }

// HoldingsLeftOut counts the holdings in another currency, which the series
// does not have.
func (s Series) HoldingsLeftOut() int { return s.holdingsLeftOut }

// At is the point of the last valuation day on or before day: between two
// valuations the portfolio keeps the value of the earlier one.
func (s Series) At(day shared.Date) (Point, error) {
	count := sort.Search(len(s.points), func(i int) bool { return s.points[i].day.After(day) })
	if count == 0 {
		return Point{}, ErrNotTracked
	}
	return s.points[count-1], nil
}

func (s Series) Each(visit func(Point)) {
	for _, p := range s.points {
		visit(p)
	}
}

// Measured is the period that a report over requested covers. It opens at
// the last valuation on or before the start, or on the first tracked day, so
// the opening value has every flow after it in the period; and it closes at
// the last valuation on or before the end.
func (s Series) Measured(requested shared.DateRange) (shared.DateRange, error) {
	w, err := s.window(requested)
	return w.period, err
}

func (s Series) window(requested shared.DateRange) (window, error) {
	end, err := s.At(requested.To())
	if err != nil {
		return window{}, err
	}
	start, err := s.At(latest(requested.From(), s.TrackedSince()))
	if err != nil {
		return window{}, err
	}
	period, err := shared.NewDateRange(start.day, end.day)
	return window{period: period, start: start, end: end, ends: s.endingWithin(period)}, err
}

func (s Series) endingWithin(period shared.DateRange) []Point {
	var ends []Point
	for _, p := range s.points {
		ends = append(ends, p.endingWithin(period)...)
	}
	return ends
}

func (p Point) endingWithin(period shared.DateRange) []Point {
	if !p.day.After(period.From()) || p.day.After(period.To()) {
		return nil
	}
	return []Point{p}
}

func latest(a, b shared.Date) shared.Date {
	if a.After(b) {
		return a
	}
	return b
}
