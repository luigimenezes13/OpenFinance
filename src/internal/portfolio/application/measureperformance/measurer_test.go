package measureperformance_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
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

var (
	ana = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	cdb = must(holding.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000c1")))
)

func position(asOf shared.Date, net int64) holding.RecordedPosition {
	amount := shared.BRL.Cents(net)
	return holding.RecordedPosition{Holding: cdb, Snapshot: must(holding.NewPositionSnapshot(asOf, amount, amount, shared.BRL.Cents(0)))}
}

// history answers what ana recorded, and remembers the periods it was read for.
type history struct {
	positions []holding.RecordedPosition
	read      []shared.DateRange
}

func (h *history) Positions(_ context.Context, investor shared.InvestorID, period shared.DateRange) ([]holding.RecordedPosition, error) {
	h.read = append(h.read, period)
	if investor != ana {
		return nil, nil
	}
	return h.positions, nil
}

func (h *history) Movements(context.Context, shared.InvestorID, shared.DateRange) ([]holding.RecordedMovement, error) {
	return nil, nil
}

// fixedBenchmark publishes 0.1% on every day it is asked for, or fails.
type fixedBenchmark struct {
	asked  []shared.DateRange
	failed bool
}

func (b *fixedBenchmark) Name() string { return "CDI" }

func (b *fixedBenchmark) DailyRates(_ context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	b.asked = append(b.asked, period)
	if b.failed {
		return benchmark.DailyRates{}, benchmark.ErrUnavailable
	}
	var rates []benchmark.DailyRate
	for day := period.From(); !day.After(period.To()); day = day.AddDays(1) {
		rates = append(rates, benchmark.NewDailyRate(day, must(shared.NewRate(1, 1000))))
	}
	return benchmark.NewDailyRates(rates...), nil
}

func newMeasurer() (*measureperformance.Measurer, *history, *fixedBenchmark) {
	recorded := &history{positions: []holding.RecordedPosition{position(december(1), 100000), position(december(3), 101000)}}
	cdi := &fixedBenchmark{}
	now := func() time.Time { return time.Date(2026, time.December, 11, 15, 0, 0, 0, time.UTC) }
	return measureperformance.New(recorded, cdi, now), recorded, cdi
}

var dateRangeOptions = cmp.AllowUnexported(shared.DateRange{})

func TestMeasure(t *testing.T) {
	t.Run("should measure from the first tracked day to today when no day is given: 101000/100000 - 1 = 0.01; CDI 1.001 x 1.001 - 1 = 0.002001; benchmark 100200.1, rounded 100200", func(t *testing.T) {
		measurer, recorded, cdi := newMeasurer()

		got, err := measurer.Measure(t.Context(), ana, measureperformance.Request{})
		if err != nil {
			t.Fatalf("Measure() error = %v", err)
		}
		want := view.Performance{
			From:         december(1).Time(),
			To:           december(3).Time(),
			TrackedSince: december(1).Time(),
			Currency:     "BRL",
			StartValue:   100000,
			EndValue:     101000,
			NetFlows:     0,
			Gain:         1000,
			Return:       "0.01000000",
			Benchmark:    view.BenchmarkComparison{Name: "CDI", Return: "0.00200100", Gain: 200, RatesUntil: december(3).Time()},
			ExcessGain:   800,
			ExcessReturn: "0.00799900",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Measure() mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]shared.DateRange{shared.Until(december(11))}, recorded.read, dateRangeOptions); diff != "" {
			t.Errorf("read the history for (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]shared.DateRange{must(shared.NewDateRange(december(1), december(3)))}, cdi.asked, dateRangeOptions); diff != "" {
			t.Errorf("asked the benchmark for (-want +got):\n%s", diff)
		}
	})
	t.Run("should end today in UTC, the zone of the days of the history", func(t *testing.T) {
		recorded := &history{positions: []holding.RecordedPosition{position(december(1), 100000)}}
		lateInSaoPaulo := func() time.Time {
			return time.Date(2026, time.December, 11, 23, 30, 0, 0, time.FixedZone("BRT", -3*60*60))
		}
		measurer := measureperformance.New(recorded, &fixedBenchmark{}, lateInSaoPaulo)

		if _, err := measurer.Measure(t.Context(), ana, measureperformance.Request{}); err != nil {
			t.Fatalf("Measure() error = %v", err)
		}
		if diff := cmp.Diff([]shared.DateRange{shared.Until(december(12))}, recorded.read, dateRangeOptions); diff != "" {
			t.Errorf("read the history for (-want +got):\n%s", diff)
		}
	})
	t.Run("should read the history up to the requested end", func(t *testing.T) {
		measurer, recorded, _ := newMeasurer()

		if _, err := measurer.Measure(t.Context(), ana, measureperformance.Request{From: december(1), To: december(2)}); err != nil {
			t.Fatalf("Measure() error = %v", err)
		}
		if diff := cmp.Diff([]shared.DateRange{shared.Until(december(2))}, recorded.read, dateRangeOptions); diff != "" {
			t.Errorf("read the history for (-want +got):\n%s", diff)
		}
	})

	tests := []struct {
		name     string
		investor shared.InvestorID
		request  measureperformance.Request
		failed   bool
		wantErr  error
	}{
		{"should refuse an investor without tracked positions", must(shared.NewInvestorID(uuid.New())), measureperformance.Request{}, false, performance.ErrNotTracked},
		{"should refuse a period that ends before it starts", ana, measureperformance.Request{From: december(3), To: december(1)}, false, shared.ErrDateRange},
		{"should tell when the benchmark is unavailable", ana, measureperformance.Request{}, true, benchmark.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			measurer, _, cdi := newMeasurer()
			cdi.failed = tt.failed
			if _, err := measurer.Measure(t.Context(), tt.investor, tt.request); !errors.Is(err, tt.wantErr) {
				t.Errorf("Measure() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
