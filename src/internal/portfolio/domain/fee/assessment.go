package fee

import (
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type ID = shared.TypedID[Assessment]

func NewID(value uuid.UUID) (ID, error) {
	return shared.NewTypedID[Assessment](value)
}

// Input is what an assessment is calculated from: the portfolio of the
// investor and the published rates of the benchmark over the semester.
type Input struct {
	Portfolio performance.Series
	Benchmark string
	Rates     benchmark.DailyRates
}

// Assessment is the aggregate root of the performance fee of one investor in
// one semester.
type Assessment struct {
	id          ID
	investor    shared.InvestorID
	semester    Semester
	schedule    Schedule
	benchmark   string
	markBefore  HighWaterMark
	calculation calculation
	policy      ChargingPolicy
	assessedAt  time.Time
	recorder    events.Recorder
}

// Assess calculates the fee of the semester of progress, valuing the
// portfolio at its last valuation on or before the last day of the semester.
// The semester must be ready on the day of assessedAt in UTC, the zone of the
// days of the portfolio: closed, with a rate of the benchmark published after
// its last day (see Progress.IsReadyOn).
func Assess(id ID, investor shared.InvestorID, progress Progress, input Input, schedule Schedule, policy ChargingPolicy, assessedAt time.Time) (*Assessment, error) {
	if err := requireIdentities(id, investor); err != nil {
		return nil, err
	}
	end, err := progress.closedEnd(input, shared.DateOf(assessedAt.UTC()))
	if err != nil {
		return nil, err
	}
	calculated, err := calculate(progress.mark, end, input.Rates, schedule)
	if err != nil {
		return nil, err
	}
	a := &Assessment{
		id:          id,
		investor:    investor,
		semester:    progress.semester,
		schedule:    schedule,
		benchmark:   input.Benchmark,
		markBefore:  progress.mark,
		calculation: calculated,
		policy:      policy,
		assessedAt:  assessedAt,
	}
	a.recorder.Record(a.assessed())
	return a, nil
}

func requireIdentities(id ID, investor shared.InvestorID) error {
	if id == (ID{}) || investor == (shared.InvestorID{}) {
		return shared.ErrIdentity
	}
	return nil
}

func (a *Assessment) assessed() PerformanceFeeAssessed {
	return PerformanceFeeAssessed{
		assessment: a.id,
		investor:   a.investor,
		semester:   a.semester,
		calculated: a.Calculated(),
		due:        a.Due(),
		charging:   a.policy.Code(),
		occurredAt: a.assessedAt,
	}
}

func (a *Assessment) ID() ID { return a.id }

func (a *Assessment) Semester() Semester { return a.semester }

func (a *Assessment) Calculated() shared.Money { return a.calculation.calculated }

// Due is what the charging policy makes due of the calculated fee. The only
// policy is ChargingDisabled, so it is zero, always: the fee is calculated
// and never charged.
func (a *Assessment) Due() shared.Money { return a.policy.Due(a.Calculated()) }

// Progress is where the next semester starts: the semester after this one,
// from the mark this one left.
func (a *Assessment) Progress() Progress {
	return Progress{semester: a.semester.Next(), mark: a.calculation.markAfter}
}

func (a *Assessment) RecordedEvents() []events.Event { return a.recorder.Pull() }
