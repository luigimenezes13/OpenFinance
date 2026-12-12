package view

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
)

// FeeAssessments are the assessments of an investor in semester order, and
// the charging policy in force. Money is in cents, rates are decimal text
// with eight places.
type FeeAssessments struct {
	Charging    string
	Assessments []FeeAssessment
}

type FeeAssessment struct {
	Semester           string
	From               time.Time
	To                 time.Time
	Currency           string
	PortfolioValue     int64
	Index              string
	HighWaterMark      HighWaterMark
	Benchmark          FeeBenchmark
	Excess             int64
	FeeRate            string
	CalculatedFee      int64
	DueFee             int64
	Charging           string
	HighWaterMarkAfter HighWaterMark
	AssessedAt         time.Time
}

type HighWaterMark struct {
	Index string
	Day   time.Time
}

type FeeBenchmark struct {
	Name   string
	Share  string
	Factor string
}

func FromAssessments(assessments fee.Assessments, policy fee.ChargingPolicy) FeeAssessments {
	listed := []FeeAssessment{}
	assessments.Each(func(a *fee.Assessment) { listed = append(listed, fromAssessment(a)) })
	return FeeAssessments{Charging: policy.Code(), Assessments: listed}
}

func fromAssessment(a *fee.Assessment) FeeAssessment {
	m := a.Memento()
	return FeeAssessment{
		Semester:           m.Semester.Code(),
		From:               m.Semester.FirstDay().Time(),
		To:                 m.Semester.LastDay().Time(),
		Currency:           m.PortfolioValue.Currency().Code(),
		PortfolioValue:     m.PortfolioValue.Cents(),
		Index:              m.Index.String(),
		HighWaterMark:      fromMark(m.MarkBefore),
		Benchmark:          FeeBenchmark{Name: m.Benchmark, Share: m.Schedule.BenchmarkShare().String(), Factor: m.BenchmarkFactor.String()},
		Excess:             m.Excess.Cents(),
		FeeRate:            m.Schedule.Rate().String(),
		CalculatedFee:      m.Calculated.Cents(),
		DueFee:             a.Due().Cents(),
		Charging:           m.Charging,
		HighWaterMarkAfter: fromMark(m.MarkAfter),
		AssessedAt:         m.AssessedAt,
	}
}

func fromMark(mark fee.HighWaterMark) HighWaterMark {
	return HighWaterMark{Index: mark.Index().String(), Day: mark.Day().Time()}
}
