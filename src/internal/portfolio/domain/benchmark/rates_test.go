package benchmark_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func day(month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(2026, month, number, 0, 0, 0, 0, time.UTC))
}

func rate(numerator, denominator int64) shared.Rate {
	r, err := shared.NewRate(numerator, denominator)
	if err != nil {
		panic(err)
	}
	return r
}

func published() benchmark.DailyRates {
	return benchmark.NewDailyRates(
		benchmark.NewDailyRate(day(time.December, 7), rate(3, 1000)),
		benchmark.NewDailyRate(day(time.December, 4), rate(2, 1000)),
		benchmark.NewDailyRate(day(time.December, 3), rate(1, 1000)),
	)
}

func TestDailyRatesFactor(t *testing.T) {
	tests := []struct {
		name string
		from shared.Date
		to   shared.Date
		want shared.Rate
	}{
		{"should compound every published day: 1.001 x 1.002 x 1.003 = 1.006011006", day(time.December, 2), day(time.December, 7), rate(1006011006, 1_000_000_000)},
		{"should leave the first day out: 1.002 x 1.003 = 1.005006", day(time.December, 3), day(time.December, 7), rate(1005006, 1_000_000)},
		{"should take the last day in: 1.001 x 1.002 = 1.003002", day(time.December, 2), day(time.December, 4), rate(1003002, 1_000_000)},
		{"should be 1 over a weekend without published rates", day(time.December, 4), day(time.December, 6), rate(1, 1)},
		{"should be 1 over no days", day(time.December, 4), day(time.December, 4), rate(1, 1)},
		{"should be 1 after the last published day", day(time.December, 7), day(time.December, 11), rate(1, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := published().Factor(tt.from, tt.to); !got.Equal(tt.want) {
				t.Errorf("Factor(%v, %v) = %v, want %v", tt.from, tt.to, got.Ratio(), tt.want.Ratio())
			}
		})
	}
}

func TestDailyRatesLastPublished(t *testing.T) {
	tests := []struct {
		name      string
		from      shared.Date
		to        shared.Date
		wantDay   shared.Date
		wantFound bool
	}{
		{"should find the last published day up to the end", day(time.December, 2), day(time.December, 11), day(time.December, 7), true},
		{"should not look after the end", day(time.December, 2), day(time.December, 6), day(time.December, 4), true},
		{"should find nothing when no day after the start was published", day(time.December, 7), day(time.December, 11), shared.Date{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := published().LastPublished(tt.from, tt.to)
			if found != tt.wantFound || !got.Equal(tt.wantDay) {
				t.Errorf("LastPublished(%v, %v) = %v, %v, want %v, %v", tt.from, tt.to, got, found, tt.wantDay, tt.wantFound)
			}
		})
	}
}

func TestNewDailyRates(t *testing.T) {
	t.Run("should keep one rate per day in day order, the last given winning", func(t *testing.T) {
		rates := benchmark.NewDailyRates(
			benchmark.NewDailyRate(day(time.December, 4), rate(2, 1000)),
			benchmark.NewDailyRate(day(time.December, 3), rate(9, 1000)),
			benchmark.NewDailyRate(day(time.December, 3), rate(1, 1000)),
		)
		var got []string
		rates.Each(func(r benchmark.DailyRate) { got = append(got, r.Day().String()+" "+r.Rate().String()) })
		want := []string{"2026-12-03 0.00100000", "2026-12-04 0.00200000"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("rates mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestDailyRatesScaledFactor(t *testing.T) {
	tests := []struct {
		name  string
		share shared.Rate
		from  shared.Date
		to    shared.Date
		want  shared.Rate
	}{
		{"should compound 110% of each day: 1.0011 x 1.0022 x 1.0033 = 1.00662638...", rate(11, 10), day(time.December, 2), day(time.December, 7), rate(1001100000, 1_000_000_000).Multiply(rate(10022, 10000)).Multiply(rate(10033, 10000))},
		{"should be the factor itself at 100%", rate(1, 1), day(time.December, 2), day(time.December, 7), rate(1006011006, 1_000_000_000)},
		{"should leave the first day out and take the last in", rate(2, 1), day(time.December, 3), day(time.December, 4), rate(1004, 1000)},
		{"should be 1 over no published day", rate(11, 10), day(time.December, 4), day(time.December, 6), rate(1, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := published().ScaledFactor(tt.share, tt.from, tt.to); !got.Equal(tt.want) {
				t.Errorf("ScaledFactor(%v, %v, %v) = %v, want %v", tt.share, tt.from, tt.to, got.Ratio(), tt.want.Ratio())
			}
		})
	}
}
