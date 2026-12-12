package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func on(year int, month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(year, month, number, 0, 0, 0, 0, time.UTC))
}

// holdThroughFirstHalf records a CDB worth 10000.00 on january 2 2026 and
// 11000.00 on june 30 2026: index 1.10 at the end of 2026-H1.
func (c portfolioClient) holdThroughFirstHalf(investor shared.InvestorID) {
	c.t.Helper()
	opened := must(connection.Open(must(connection.NewID(uuid.New())), investor, "mock", uuid.NewString(), "Banco Mock", time.Now()))
	if err := persistence.NewConnections(c.db).Add(c.t.Context(), opened); err != nil {
		c.t.Fatalf("Add() error = %v", err)
	}
	cdb := must(holding.Open(must(holding.NewID(uuid.New())), investor, opened.ID(), "cdb", "CDB", holding.FixedIncome, shared.BRL))
	c.keep(cdb, func() error { return cdb.Record(snapshotOf(on(2026, time.January, 2), 1_000_000)) })
	c.keep(cdb, func() error { return cdb.Record(snapshotOf(on(2026, time.June, 30), 1_100_000)) })
}

const wantNotice = "Simulação: a taxa sobre o ganho é só calculada, no molde da Res. CVM 175, e nada é cobrado. O valor devido é sempre zero."

func TestPortfolioFeeAssessments(t *testing.T) {
	c := startPortfolio(t)
	c.holdThroughFirstHalf(c.investor("ana"))
	firstHalf := map[string]any{
		"semester": "2026-H1", "from": "2026-01-01", "to": "2026-06-30", "currency": "BRL",
		"portfolio_value": json.Number("1100000"), "index": "1.10000000",
		"high_water_mark": map[string]any{"index": "1.00000000", "day": "2026-01-02"},
		"benchmark":       map[string]any{"name": "CDI", "share": "1.00000000", "factor": "1.06660892"},
		"excess":          json.Number("33391"), "fee_rate": "0.20000000",
		"calculated_fee": json.Number("6678"), "due_fee": json.Number("0"), "charging": "disabled",
		"high_water_mark_after": map[string]any{"index": "1.10000000", "day": "2026-06-30"},
		"assessed_at":           "2026-12-11T12:00:00Z",
	}
	assessed := map[string]any{"charging": "disabled", "notice": wantNotice, "assessments": []any{firstHalf}}

	t.Run("should list nothing before the first assessment", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/portfolio/fee-assessments", "")
		want := map[string]any{"charging": "disabled", "notice": wantNotice, "assessments": []any{}}
		if status != http.StatusOK {
			t.Fatalf("GET fee-assessments = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(want, body); diff != "" {
			t.Errorf("fee-assessments mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should assess the closed semester against 100% of the CDI of 0.050788% a weekday: 127 weekdays, factor 1.06660892; 11000.00 x (1 - 1.06660892/1.10) = 333.91; 20% = 66.78, and nothing due", func(t *testing.T) {
		status, body := c.send("ana", "POST", "/v1/portfolio/fee-assessments", "")
		if status != http.StatusOK {
			t.Fatalf("POST fee-assessments = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(assessed, body); diff != "" {
			t.Errorf("fee-assessments mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should store nothing more when nothing is pending, and list the same", func(t *testing.T) {
		status, body := c.send("ana", "POST", "/v1/portfolio/fee-assessments", "")
		if status != http.StatusOK || c.count("portfolio_fee_assessments") != 1 {
			t.Fatalf("POST fee-assessments again = %d %v with %d rows, want 200 and 1 row", status, body, c.count("portfolio_fee_assessments"))
		}
		if diff := cmp.Diff(assessed, body); diff != "" {
			t.Errorf("POST fee-assessments again mismatch (-want +got):\n%s", diff)
		}
		_, listed := c.send("ana", "GET", "/v1/portfolio/fee-assessments", "")
		if diff := cmp.Diff(assessed, listed); diff != "" {
			t.Errorf("GET fee-assessments mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should list nothing of another investor", func(t *testing.T) {
		_, body := c.send("bia", "GET", "/v1/portfolio/fee-assessments", "")
		if got := field(body, "assessments"); len(got.([]any)) != 0 {
			t.Errorf("GET fee-assessments as bia = %v, want none", got)
		}
	})
	t.Run("should refuse to assess an investor without a synchronized position", func(t *testing.T) {
		status, body := c.send("bia", "POST", "/v1/portfolio/fee-assessments", "")
		if status != http.StatusNotFound || errorCode(body) != "portfolio_not_tracked" {
			t.Errorf("POST fee-assessments as bia = %d %v, want 404 portfolio_not_tracked", status, body)
		}
	})
}

func TestPortfolioFeeAssessmentsWithoutBenchmark(t *testing.T) {
	t.Run("should answer 502 when the benchmark is unavailable, and store nothing", func(t *testing.T) {
		c := startPortfolioWith(t, unavailableBenchmark{})
		c.holdThroughFirstHalf(c.investor("ana"))
		status, body := c.send("ana", "POST", "/v1/portfolio/fee-assessments", "")
		if status != http.StatusBadGateway || errorCode(body) != "benchmark_unavailable" || c.count("portfolio_fee_assessments") != 0 {
			t.Errorf("POST fee-assessments = %d %v, want 502 benchmark_unavailable and nothing stored", status, body)
		}
	})
}
