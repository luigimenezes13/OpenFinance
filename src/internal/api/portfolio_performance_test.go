package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func december(number int) shared.Date {
	return shared.DateOf(time.Date(2026, time.December, number, 0, 0, 0, 0, time.UTC))
}

func (c portfolioClient) investor(as string) shared.InvestorID {
	c.t.Helper()
	status, body := c.send(as, "GET", "/v1/me", "")
	if status != http.StatusOK {
		c.t.Fatalf("GET /v1/me = %d %v", status, body)
	}
	return must(shared.NewInvestorID(uuid.MustParse(field(body, "user_id").(string))))
}

// holdCDB records a CDB worth 1000.00 on december 1, 1515.00 on december 3
// after a contribution of 500.00 on december 2, and 1530.15 on december 7.
func (c portfolioClient) holdCDB(investor shared.InvestorID) {
	c.t.Helper()
	ctx := c.t.Context()
	opened := must(connection.Open(must(connection.NewID(uuid.New())), investor, "mock", uuid.NewString(), "Banco Mock", time.Now()))
	if err := persistence.NewConnections(c.db).Add(ctx, opened); err != nil {
		c.t.Fatalf("Add() error = %v", err)
	}
	cdb := must(holding.Open(must(holding.NewID(uuid.New())), investor, opened.ID(), "cdb", "CDB", holding.FixedIncome, shared.BRL))
	contribution := must(holding.NewMovement("contribution", holding.Contribution, shared.BRL.Cents(50000), december(2).Time().Add(15*time.Hour)))
	steps := []func() error{
		func() error { return cdb.Record(snapshotOf(december(1), 100000)) },
		func() error { return cdb.Register(contribution) },
		func() error { return cdb.Record(snapshotOf(december(3), 151500)) },
		func() error { return cdb.Record(snapshotOf(december(7), 153015)) },
	}
	for _, step := range steps {
		c.keep(cdb, step)
	}
}

func (c portfolioClient) keep(h *holding.Holding, change func() error) {
	c.t.Helper()
	if err := change(); err != nil {
		c.t.Fatalf("change holding: %v", err)
	}
	if err := persistence.NewHoldings(c.db).SaveAll(c.t.Context(), holding.NewHoldings(h)); err != nil {
		c.t.Fatalf("SaveAll() error = %v", err)
	}
}

func snapshotOf(asOf shared.Date, net int64) holding.PositionSnapshot {
	amount := shared.BRL.Cents(net)
	return must(holding.NewPositionSnapshot(asOf, amount, amount, shared.BRL.Cents(0)))
}

func TestPortfolioPerformance(t *testing.T) {
	c := startPortfolio(t)
	c.holdCDB(c.investor("ana"))

	t.Run("should measure the return against the CDI of 0.050788% a weekday", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/portfolio/performance?from=2026-12-01&to=2026-12-07", "")
		if status != http.StatusOK {
			t.Fatalf("GET performance = %d %v, want 200", status, body)
		}
		want := map[string]any{
			"from": "2026-12-01", "to": "2026-12-07", "tracked_since": "2026-12-01", "currency": "BRL",
			"start_value": json.Number("100000"), "end_value": json.Number("153015"),
			"net_flows": json.Number("50000"), "gain": json.Number("3015"), "return": "0.02515000",
			"benchmark": map[string]any{
				"name": "CDI", "return": "0.00203307", "gain": json.Number("254"), "rates_until": "2026-12-07",
			},
			"excess_gain": json.Number("2761"), "excess_return": "0.02311693", "holdings_left_out": json.Number("0"),
		}
		if diff := cmp.Diff(want, body); diff != "" {
			t.Errorf("performance mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should open at the first tracked day and close at the last valuation without days given", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/portfolio/performance", "")
		if status != http.StatusOK || field(body, "from") != "2026-12-01" || field(body, "to") != "2026-12-07" {
			t.Errorf("GET performance = %d %v, want 2026-12-01 to 2026-12-07", status, body)
		}
	})

	tests := []struct {
		name       string
		as         string
		query      string
		wantStatus int
		wantCode   string
	}{
		{"should refuse an investor without a synchronized position", "bia", "", 404, "portfolio_not_tracked"},
		{"should refuse a period that ends before the first tracked day", "ana", "?to=2026-11-30", 404, "portfolio_not_tracked"},
		{"should refuse a period that ends before it starts", "ana", "?from=2026-12-07&to=2026-12-01", 422, "invalid_period"},
		{"should refuse a start that is not a date", "ana", "?from=01/12/2026", 400, "bad_request"},
		{"should refuse an end that is not a date", "ana", "?to=amanhã", 400, "bad_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := c.send(tt.as, "GET", "/v1/portfolio/performance"+tt.query, "")
			if status != tt.wantStatus || errorCode(body) != tt.wantCode {
				t.Errorf("GET performance%s = %d %v, want %d %s", tt.query, status, body, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

type unavailableBenchmark struct{}

func (unavailableBenchmark) Name() string { return "CDI" }

func (unavailableBenchmark) DailyRates(context.Context, shared.DateRange) (benchmark.DailyRates, error) {
	return benchmark.DailyRates{}, benchmark.ErrUnavailable
}

func TestPortfolioPerformanceWithoutBenchmark(t *testing.T) {
	t.Run("should answer 502 when the benchmark is unavailable", func(t *testing.T) {
		c := startPortfolioWith(t, unavailableBenchmark{})
		c.holdCDB(c.investor("ana"))
		status, body := c.send("ana", "GET", "/v1/portfolio/performance", "")
		if status != http.StatusBadGateway || errorCode(body) != "benchmark_unavailable" {
			t.Errorf("GET performance = %d %v, want 502 benchmark_unavailable", status, body)
		}
	})
}

func TestPortfolioPerformanceAfterSynchronization(t *testing.T) {
	t.Run("should measure nothing yet on the day of the first synchronization", func(t *testing.T) {
		c := startPortfolio(t)
		id := c.connect("ana", "item-ana")
		if status, body := c.send("ana", "POST", "/v1/portfolio/connections/"+id+"/synchronizations", ""); status != http.StatusOK {
			t.Fatalf("synchronization = %d %v", status, body)
		}
		status, body := c.send("ana", "GET", "/v1/portfolio/performance", "")
		today := time.Now().UTC().Format(time.DateOnly)
		want := map[string]any{
			"from": today, "to": today, "tracked_since": today, "currency": "BRL",
			"start_value": json.Number("187065"), "end_value": json.Number("187065"),
			"net_flows": json.Number("0"), "gain": json.Number("0"), "return": "0.00000000",
			"benchmark":   map[string]any{"name": "CDI", "return": "0.00000000", "gain": json.Number("0"), "rates_until": nil},
			"excess_gain": json.Number("0"), "excess_return": "0.00000000", "holdings_left_out": json.Number("0"),
		}
		if status != http.StatusOK {
			t.Fatalf("GET performance = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(want, body); diff != "" {
			t.Errorf("performance mismatch (-want +got):\n%s", diff)
		}
	})
}
