package fee

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Memento is the state of an Assessment, for the repository to store and
// load. It has no due amount: that is never stored state, but what the
// charging policy named by Charging makes due, and FromMemento accepts only a
// policy that exists.
type Memento struct {
	ID              ID
	Investor        shared.InvestorID
	Semester        Semester
	Schedule        Schedule
	Benchmark       string
	MarkBefore      HighWaterMark
	ValuedOn        shared.Date
	PortfolioValue  shared.Money
	Index           shared.Rate
	BenchmarkFactor shared.Rate
	Excess          shared.Money
	Calculated      shared.Money
	MarkAfter       HighWaterMark
	Charging        string
	AssessedAt      time.Time
}

func (a *Assessment) Memento() Memento {
	return Memento{
		ID:              a.id,
		Investor:        a.investor,
		Semester:        a.semester,
		Schedule:        a.schedule,
		Benchmark:       a.benchmark,
		MarkBefore:      a.markBefore,
		ValuedOn:        a.calculation.valuedOn,
		PortfolioValue:  a.calculation.portfolioValue,
		Index:           a.calculation.index,
		BenchmarkFactor: a.calculation.benchmarkFactor,
		Excess:          a.calculation.excess,
		Calculated:      a.calculation.calculated,
		MarkAfter:       a.calculation.markAfter,
		Charging:        a.policy.Code(),
		AssessedAt:      a.assessedAt,
	}
}

// FromMemento brings back an Assessment that was stored. It records no event,
// and refuses a charging policy that does not exist.
func FromMemento(m Memento) (*Assessment, error) {
	policy, err := ChargingPolicyOf(m.Charging)
	if err != nil {
		return nil, err
	}
	return &Assessment{
		id:         m.ID,
		investor:   m.Investor,
		semester:   m.Semester,
		schedule:   m.Schedule,
		benchmark:  m.Benchmark,
		markBefore: m.MarkBefore,
		calculation: calculation{
			valuedOn:        m.ValuedOn,
			portfolioValue:  m.PortfolioValue,
			index:           m.Index,
			benchmarkFactor: m.BenchmarkFactor,
			excess:          m.Excess,
			calculated:      m.Calculated,
			markAfter:       m.MarkAfter,
		},
		policy:     policy,
		assessedAt: m.AssessedAt,
	}, nil
}
