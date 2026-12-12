package fee

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

const monthsInSemester = 6

var semesterCode = regexp.MustCompile(`^([0-9]{4})-H([12])$`)

// Semester is a calendar half year: January to June is H1, July to December
// is H2. The fee is assessed once per semester (Res. CVM 175, Anexo I, art.
// 28, § 1º, III).
type Semester struct {
	ordinal int
}

func SemesterOf(day shared.Date) Semester {
	t := day.Time()
	return Semester{ordinal: t.Year()*2 + (int(t.Month())-1)/monthsInSemester}
}

// ParseSemester reads a code such as "2026-H2".
func ParseSemester(code string) (Semester, error) {
	parts := semesterCode.FindStringSubmatch(code)
	if parts == nil {
		return Semester{}, fmt.Errorf("%w: %q", ErrSemester, code)
	}
	year, _ := strconv.Atoi(parts[1])
	half, _ := strconv.Atoi(parts[2])
	return Semester{ordinal: year*2 + half - 1}, nil
}

func (s Semester) Code() string { return fmt.Sprintf("%04d-H%d", s.year(), s.half()) }

func (s Semester) String() string { return s.Code() }

func (s Semester) FirstDay() shared.Date {
	firstMonth := time.Month(s.ordinal%2*monthsInSemester + 1)
	return shared.DateOf(time.Date(s.year(), firstMonth, 1, 0, 0, 0, 0, time.UTC))
}

func (s Semester) LastDay() shared.Date {
	return s.Next().FirstDay().AddDays(-1)
}

func (s Semester) Period() shared.DateRange {
	period, _ := shared.NewDateRange(s.FirstDay(), s.LastDay())
	return period
}

func (s Semester) Next() Semester { return Semester{ordinal: s.ordinal + 1} }

func (s Semester) previous() Semester { return Semester{ordinal: s.ordinal - 1} }

// IsClosedOn tells whether today is after the last day of the semester: the
// semester in progress is never assessed.
func (s Semester) IsClosedOn(today shared.Date) bool { return today.After(s.LastDay()) }

func (s Semester) year() int { return s.ordinal / 2 }

func (s Semester) half() int { return s.ordinal%2 + 1 }
