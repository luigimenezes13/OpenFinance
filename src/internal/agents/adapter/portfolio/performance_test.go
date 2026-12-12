package portfolio_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/portfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	portfolioperformance "github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type measurer struct {
	measured view.Performance
	err      error
	investor shared.InvestorID
	request  measureperformance.Request
}

func (m *measurer) Measure(_ context.Context, investor shared.InvestorID, request measureperformance.Request) (view.Performance, error) {
	m.investor = investor
	m.request = request
	return m.measured, m.err
}

func day(month time.Month, d int) time.Time {
	return time.Date(2026, month, d, 0, 0, 0, 0, time.UTC)
}

func TestPerformance(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	ana, err := user.NewID(id)
	if err != nil {
		t.Fatal(err)
	}
	window := performance.WindowEndingOn(performance.DayOf(day(time.December, 1)), 30)
	measured := view.Performance{
		From:      day(time.November, 1),
		To:        day(time.December, 1),
		Return:    "0.00420000",
		Benchmark: view.BenchmarkComparison{Name: "CDI", Return: "0.01010000", RatesUntil: day(time.November, 30)},
	}

	t.Run("should ask Portfolio for the window of the investor with the same id", func(t *testing.T) {
		m := &measurer{measured: measured}

		if _, err := portfolio.NewPerformance(m).Compare(t.Context(), ana, window); err != nil {
			t.Fatal(err)
		}

		want := measureperformance.Request{From: shared.DateOf(day(time.November, 1)), To: shared.DateOf(day(time.December, 1))}
		if m.investor.UUID() != id || !cmp.Equal(want, m.request, cmp.AllowUnexported(shared.Date{})) {
			t.Errorf("asked %v for %+v, want %v for %+v", m.investor, m.request, id, want)
		}
	})
	t.Run("should read the measured window, both returns and the last published day exactly", func(t *testing.T) {
		got, err := portfolio.NewPerformance(&measurer{measured: measured}).Compare(t.Context(), ana, window)

		if err != nil {
			t.Fatal(err)
		}
		if !got.Covers(window) || !got.PortfolioTrailsBenchmark() || got.BenchmarkName() != "CDI" || got.BenchmarkPublishedUntil().String() != "2026-11-30" {
			t.Errorf("comparison = %+v", got)
		}
		if got.PortfolioReturn().Ratio().FloatString(8) != "0.00420000" || got.BenchmarkReturn().Ratio().FloatString(8) != "0.01010000" {
			t.Errorf("returns = %v and %v", got.PortfolioReturn().Ratio(), got.BenchmarkReturn().Ratio())
		}
	})
	t.Run("should read no published day when the benchmark published nothing", func(t *testing.T) {
		silent := measured
		silent.Benchmark.RatesUntil = time.Time{}

		got, err := portfolio.NewPerformance(&measurer{measured: silent}).Compare(t.Context(), ana, window)

		if err != nil || got.Covers(window) {
			t.Errorf("Compare() = %+v, %v, want a comparison that does not cover the window", got, err)
		}
	})
	errDown := errors.New("bcb down")
	tests := []struct {
		name string
		err  error
		want error
	}{
		{"should read a portfolio without positions as not measurable", portfolioperformance.ErrNotTracked, performance.ErrNotMeasurable},
		{"should pass any other failure on", errDown, errDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := portfolio.NewPerformance(&measurer{err: tt.err}).Compare(t.Context(), ana, window)

			if !errors.Is(err, tt.want) {
				t.Errorf("Compare() error = %v, want %v", err, tt.want)
			}
		})
	}
	t.Run("should refuse a return that is not a decimal", func(t *testing.T) {
		broken := measured
		broken.Return = "1e-3"

		_, err := portfolio.NewPerformance(&measurer{measured: broken}).Compare(t.Context(), ana, window)

		if !errors.Is(err, performance.ErrReturn) {
			t.Errorf("Compare() error = %v, want %v", err, performance.ErrReturn)
		}
	})
}
