package performance_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var reportOptions = cmp.Options{moneyOptions, cmp.AllowUnexported(shared.DateRange{})}

// measuredSeries is worth 100000 on december 1, gets a contribution of 50000
// on december 2, is worth 151500 on december 3 and 153015 on december 7: the
// sub-periods grow 101500/100000 = 203/200 and 153015/151500 = 101/100.
func measuredSeries() performance.Series {
	return must(performance.Track(
		[]holding.RecordedPosition{
			position(cdb, december(1), 100000),
			position(cdb, december(3), 151500),
			position(cdb, december(7), 153015),
			positionIn(shared.USD, etf, december(3), 7000),
		},
		[]holding.RecordedMovement{moved(cdb, holding.Contribution, 50000, december(2))},
	))
}

func cdi(rates ...benchmark.DailyRate) benchmark.DailyRates {
	return benchmark.NewDailyRates(rates...)
}

func published(on shared.Date, numerator, denominator int64) benchmark.DailyRate {
	return benchmark.NewDailyRate(on, rate(numerator, denominator))
}

func everyDayPublished() benchmark.DailyRates {
	return cdi(
		published(december(1), 5, 1000),
		published(december(2), 1, 1000),
		published(december(3), 1, 1000),
		published(december(4), 2, 1000),
		published(december(7), 2, 1000),
	)
}

func period(from, to shared.Date) shared.DateRange {
	return must(shared.NewDateRange(from, to))
}

func TestSeriesReport(t *testing.T) {
	tests := []struct {
		name      string
		requested shared.DateRange
		rates     benchmark.DailyRates
		want      performance.Report
	}{
		{
			name:      "should measure the whole period: 203/200 x 101/100 - 1 = 503/20000; CDI 1.001 x 1.001 x 1.002 x 1.002 - 1 = 0.006013012004; benchmark 100000 x 1.002001 + 50000 = 150200.1, x 1.004004 = 150801.5012004, rounded 150802",
			requested: period(december(1), december(7)),
			rates:     everyDayPublished(),
			want: performance.Report{
				Period:       period(december(1), december(7)),
				TrackedSince: december(1),
				StartValue:   brl(100000),
				EndValue:     brl(153015),
				NetFlows:     brl(50000),
				Gain:         brl(3015),
				Return:       rate(503, 20000),
				Benchmark: performance.Comparison{
					Return:     rate(6013012004, 1_000_000_000_000),
					Gain:       brl(802),
					RatesUntil: december(7),
				},
				ExcessGain:      brl(2213),
				ExcessReturn:    rate(19136987996, 1_000_000_000_000),
				HoldingsLeftOut: 1,
			},
		},
		{
			name:      "should open at the last valuation on or before the requested start, so no flow is lost",
			requested: period(december(2), december(7)),
			rates:     everyDayPublished(),
			want: performance.Report{
				Period:       period(december(1), december(7)),
				TrackedSince: december(1),
				StartValue:   brl(100000),
				EndValue:     brl(153015),
				NetFlows:     brl(50000),
				Gain:         brl(3015),
				Return:       rate(503, 20000),
				Benchmark: performance.Comparison{
					Return:     rate(6013012004, 1_000_000_000_000),
					Gain:       brl(802),
					RatesUntil: december(7),
				},
				ExcessGain:      brl(2213),
				ExcessReturn:    rate(19136987996, 1_000_000_000_000),
				HoldingsLeftOut: 1,
			},
		},
		{
			name:      "should measure from a later valuation: 153015/151500 - 1 = 1/100; CDI 1.002 x 1.002 - 1 = 0.004004; benchmark 151500 x 1.004004 = 152106.606, rounded 152107",
			requested: period(december(3), december(7)),
			rates:     everyDayPublished(),
			want: performance.Report{
				Period:       period(december(3), december(7)),
				TrackedSince: december(1),
				StartValue:   brl(151500),
				EndValue:     brl(153015),
				NetFlows:     brl(0),
				Gain:         brl(1515),
				Return:       rate(1, 100),
				Benchmark: performance.Comparison{
					Return:     rate(4004, 1_000_000),
					Gain:       brl(607),
					RatesUntil: december(7),
				},
				ExcessGain:      brl(908),
				ExcessReturn:    rate(5996, 1_000_000),
				HoldingsLeftOut: 1,
			},
		},
		{
			name:      "should start at the first tracked day when the request starts before it: 203/200 - 1 = 3/200; CDI 1.001 x 1.001 - 1 = 0.002001; benchmark 150200.1, rounded 150200",
			requested: period(november(1), december(3)),
			rates:     everyDayPublished(),
			want: performance.Report{
				Period:       period(december(1), december(3)),
				TrackedSince: december(1),
				StartValue:   brl(100000),
				EndValue:     brl(151500),
				NetFlows:     brl(50000),
				Gain:         brl(1500),
				Return:       rate(3, 200),
				Benchmark: performance.Comparison{
					Return:     rate(2001, 1_000_000),
					Gain:       brl(200),
					RatesUntil: december(3),
				},
				ExcessGain:      brl(1300),
				ExcessReturn:    rate(12999, 1_000_000),
				HoldingsLeftOut: 1,
			},
		},
		{
			name:      "should measure nothing between two valuations",
			requested: period(december(4), december(6)),
			rates:     everyDayPublished(),
			want: performance.Report{
				Period:          period(december(3), december(3)),
				TrackedSince:    december(1),
				StartValue:      brl(151500),
				EndValue:        brl(151500),
				NetFlows:        brl(0),
				Gain:            brl(0),
				Return:          rate(0, 1),
				Benchmark:       performance.Comparison{Return: rate(0, 1), Gain: brl(0)},
				ExcessGain:      brl(0),
				ExcessReturn:    rate(0, 1),
				HoldingsLeftOut: 1,
			},
		},
		{
			name:      "should compound only the published rates and tell the last one: CDI 1.001 x 1.001 x 1.002 - 1 = 0.004005002; benchmark 150200.1 x 1.002 = 150500.5002, rounded 150501",
			requested: period(december(1), december(7)),
			rates:     cdi(published(december(2), 1, 1000), published(december(3), 1, 1000), published(december(4), 2, 1000)),
			want: performance.Report{
				Period:       period(december(1), december(7)),
				TrackedSince: december(1),
				StartValue:   brl(100000),
				EndValue:     brl(153015),
				NetFlows:     brl(50000),
				Gain:         brl(3015),
				Return:       rate(503, 20000),
				Benchmark: performance.Comparison{
					Return:     rate(4005002, 1_000_000_000),
					Gain:       brl(501),
					RatesUntil: december(4),
				},
				ExcessGain:      brl(2514),
				ExcessReturn:    rate(21144998, 1_000_000_000),
				HoldingsLeftOut: 1,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := measuredSeries().Report(tt.requested, tt.rates)
			if err != nil {
				t.Fatalf("Report() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got, reportOptions); diff != "" {
				t.Errorf("Report() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should refuse a period that ends before the first tracked day", func(t *testing.T) {
		if _, err := measuredSeries().Report(period(november(1), november(30)), everyDayPublished()); !errors.Is(err, performance.ErrNotTracked) {
			t.Errorf("Report() error = %v, want ErrNotTracked", err)
		}
	})
}

func TestSeriesMeasured(t *testing.T) {
	tests := []struct {
		name      string
		requested shared.DateRange
		want      shared.DateRange
	}{
		{"should keep a period between two valuation days", period(december(1), december(7)), period(december(1), december(7))},
		{"should open at the last valuation on or before the start", period(december(2), december(7)), period(december(1), december(7))},
		{"should close at the last valuation on or before the end", period(december(1), december(31)), period(december(1), december(7))},
		{"should start at the first tracked day", period(november(1), december(3)), period(december(1), december(3))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := measuredSeries().Measured(tt.requested)
			if err != nil {
				t.Fatalf("Measured() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got, reportOptions); diff != "" {
				t.Errorf("Measured() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRequested(t *testing.T) {
	today := december(11)
	tests := []struct {
		name string
		from shared.Date
		to   shared.Date
		want shared.DateRange
	}{
		{"should keep both days when given", december(1), december(7), period(december(1), december(7))},
		{"should end today when no end is given", december(1), shared.Date{}, period(december(1), today)},
		{"should start with no day when no start is given, so the period opens at the first tracked day", shared.Date{}, december(7), period(shared.Date{}, december(7))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := performance.Requested(tt.from, tt.to, today)
			if err != nil {
				t.Fatalf("Requested() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got, reportOptions); diff != "" {
				t.Errorf("Requested() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should refuse an end before the start", func(t *testing.T) {
		if _, err := performance.Requested(december(7), december(1), today); !errors.Is(err, shared.ErrDateRange) {
			t.Errorf("Requested() error = %v, want ErrDateRange", err)
		}
	})
}
