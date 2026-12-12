package api

import (
	"net/http"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type benchmarkComparison struct {
	Name       string  `json:"name"`
	Return     string  `json:"return"`
	Gain       int64   `json:"gain"`
	RatesUntil *string `json:"rates_until"`
}

type portfolioPerformance struct {
	From            string              `json:"from"`
	To              string              `json:"to"`
	TrackedSince    string              `json:"tracked_since"`
	Currency        string              `json:"currency"`
	StartValue      int64               `json:"start_value"`
	EndValue        int64               `json:"end_value"`
	NetFlows        int64               `json:"net_flows"`
	Gain            int64               `json:"gain"`
	Return          string              `json:"return"`
	Benchmark       benchmarkComparison `json:"benchmark"`
	ExcessGain      int64               `json:"excess_gain"`
	ExcessReturn    string              `json:"excess_return"`
	HoldingsLeftOut int                 `json:"holdings_left_out"`
}

func newPortfolioPerformance(p view.Performance) portfolioPerformance {
	return portfolioPerformance{
		dateOnly(p.From), dateOnly(p.To), dateOnly(p.TrackedSince), p.Currency,
		p.StartValue, p.EndValue, p.NetFlows, p.Gain, p.Return,
		benchmarkComparison{p.Benchmark.Name, p.Benchmark.Return, p.Benchmark.Gain, orNull(dateOnly(p.Benchmark.RatesUntil))},
		p.ExcessGain, p.ExcessReturn, p.HoldingsLeftOut,
	}
}

func (s *Server) portfolioPerformance(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	from, err := optionalDay(r.URL.Query().Get("from"), "from")
	if err != nil {
		return err
	}
	to, err := optionalDay(r.URL.Query().Get("to"), "to")
	if err != nil {
		return err
	}
	measured, err := s.portfolio.Measurer.Measure(r.Context(), investor, measureperformance.Request{From: from, To: to})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newPortfolioPerformance(measured))
}

// optionalDay reads a day in the format 2026-12-31, and gives the zero day
// when text is empty.
func optionalDay(text, name string) (shared.Date, error) {
	if text == "" {
		return shared.Date{}, nil
	}
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return shared.Date{}, badRequest(name + " precisa ser uma data no formato AAAA-MM-DD (ex: 2026-12-01)")
	}
	return shared.DateOf(day), nil
}
