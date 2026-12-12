package fee

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Progress is where the next assessment of an investor starts: the semester
// to assess and the mark it has to beat.
type Progress struct {
	semester Semester
	mark     HighWaterMark
}

// FirstProgress starts at the semester of the first tracked day, from index
// 1 on that day.
func FirstProgress(trackedSince shared.Date) Progress {
	return Progress{semester: SemesterOf(trackedSince), mark: FirstHighWaterMark(trackedSince)}
}

func (p Progress) Semester() Semester { return p.semester }

func (p Progress) Mark() HighWaterMark { return p.mark }

func (p Progress) IsDueOn(today shared.Date) bool { return p.semester.IsClosedOn(today) }

// IsReadyOn tells whether the semester can be assessed today: it is closed,
// and rates published up to today include a day after its last day. A
// benchmark publishes a day only after the day ends, and may publish the last
// days of a semester late, so only a later rate proves that every rate of
// the semester is in. Until then the semester stays pending, and so does
// every semester after it.
func (p Progress) IsReadyOn(today shared.Date, rates benchmark.DailyRates) bool {
	return p.IsDueOn(today) && p.isPublishedAfterwards(today, rates)
}

func (p Progress) isPublishedAfterwards(today shared.Date, rates benchmark.DailyRates) bool {
	_, published := rates.LastPublished(p.semester.LastDay(), today)
	return published
}

// PendingPeriod is the days whose benchmark rates the closed semesters from
// this one need: from the day of the mark up to today, so it also has the
// rates that show the semesters were published in full. It is an error when
// no semester is due.
func (p Progress) PendingPeriod(today shared.Date) (shared.DateRange, error) {
	if !p.IsDueOn(today) {
		return shared.DateRange{}, ErrSemesterOpen
	}
	return shared.NewDateRange(p.mark.day, today)
}

func (p Progress) closedEnd(input Input, today shared.Date) (performance.Point, error) {
	if !p.IsDueOn(today) {
		return performance.Point{}, ErrSemesterOpen
	}
	if !p.isPublishedAfterwards(today, input.Rates) {
		return performance.Point{}, ErrBenchmarkNotPublished
	}
	end, err := input.Portfolio.At(p.semester.LastDay())
	if err != nil {
		return performance.Point{}, ErrSemesterNotTracked
	}
	return end, nil
}
