package api

import (
	"net/http"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

const feeNotice = "Simulação: a taxa sobre o ganho é só calculada, no molde da Res. CVM 175, e nada é cobrado. O valor devido é sempre zero."

type highWaterMark struct {
	Index string `json:"index"`
	Day   string `json:"day"`
}

type feeBenchmark struct {
	Name   string `json:"name"`
	Share  string `json:"share"`
	Factor string `json:"factor"`
}

type feeAssessment struct {
	Semester           string        `json:"semester"`
	From               string        `json:"from"`
	To                 string        `json:"to"`
	Currency           string        `json:"currency"`
	PortfolioValue     int64         `json:"portfolio_value"`
	Index              string        `json:"index"`
	HighWaterMark      highWaterMark `json:"high_water_mark"`
	Benchmark          feeBenchmark  `json:"benchmark"`
	Excess             int64         `json:"excess"`
	FeeRate            string        `json:"fee_rate"`
	CalculatedFee      int64         `json:"calculated_fee"`
	DueFee             int64         `json:"due_fee"`
	Charging           string        `json:"charging"`
	HighWaterMarkAfter highWaterMark `json:"high_water_mark_after"`
	AssessedAt         time.Time     `json:"assessed_at"`
}

type feeAssessments struct {
	Charging    string          `json:"charging"`
	Notice      string          `json:"notice"`
	Assessments []feeAssessment `json:"assessments"`
}

func newFeeAssessments(listed view.FeeAssessments) feeAssessments {
	out := make([]feeAssessment, len(listed.Assessments))
	for i, a := range listed.Assessments {
		out[i] = newFeeAssessment(a)
	}
	return feeAssessments{Charging: listed.Charging, Notice: feeNotice, Assessments: out}
}

func newFeeAssessment(a view.FeeAssessment) feeAssessment {
	return feeAssessment{
		a.Semester, dateOnly(a.From), dateOnly(a.To), a.Currency, a.PortfolioValue, a.Index,
		newHighWaterMark(a.HighWaterMark), feeBenchmark{a.Benchmark.Name, a.Benchmark.Share, a.Benchmark.Factor},
		a.Excess, a.FeeRate, a.CalculatedFee, a.DueFee, a.Charging, newHighWaterMark(a.HighWaterMarkAfter), a.AssessedAt.UTC(),
	}
}

func newHighWaterMark(m view.HighWaterMark) highWaterMark {
	return highWaterMark{m.Index, dateOnly(m.Day)}
}

func (s *Server) assessPerformanceFee(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	assessed, err := s.portfolio.FeeAssessor.Assess(r.Context(), investor)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newFeeAssessments(assessed))
}

func (s *Server) listFeeAssessments(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	listed, err := s.portfolio.FeeLister.List(r.Context(), investor)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newFeeAssessments(listed))
}
