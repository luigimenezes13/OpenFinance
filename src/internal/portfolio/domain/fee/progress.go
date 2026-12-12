package fee

import (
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

// PendingPeriod is the days whose benchmark rates every closed semester from
// this one needs: from the day of the mark to the last day of the last
// semester closed on today. It is an error when no semester is due.
func (p Progress) PendingPeriod(today shared.Date) (shared.DateRange, error) {
	return shared.NewDateRange(p.mark.day, SemesterOf(today).previous().LastDay())
}

func (p Progress) closedEnd(portfolio performance.Series, today shared.Date) (performance.Point, error) {
	if !p.IsDueOn(today) {
		return performance.Point{}, ErrSemesterOpen
	}
	end, err := portfolio.At(p.semester.LastDay())
	if err != nil {
		return performance.Point{}, ErrSemesterNotTracked
	}
	return end, nil
}
