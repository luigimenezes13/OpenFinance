package persistence_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func day(month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(2026, month, number, 0, 0, 0, 0, time.UTC))
}

func span(from, to shared.Date) shared.DateRange {
	return mustID(shared.NewDateRange(from, to))
}

// publishedSource publishes a rate on every weekday of november and december
// 2026, and remembers each period it was asked for.
type publishedSource struct {
	mutex  sync.Mutex
	asked  []string
	failed bool
}

func (s *publishedSource) Name() string { return "CDI" }

func (s *publishedSource) DailyRates(_ context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.asked = append(s.asked, period.From().String()+".."+period.To().String())
	if s.failed {
		return benchmark.DailyRates{}, benchmark.ErrUnavailable
	}
	var rates []benchmark.DailyRate
	for d := period.From(); !d.After(period.To()); d = d.AddDays(1) {
		rates = append(rates, weekdayRate(d)...)
	}
	return benchmark.NewDailyRates(rates...), nil
}

func weekdayRate(d shared.Date) []benchmark.DailyRate {
	if d.Time().Weekday() == time.Saturday || d.Time().Weekday() == time.Sunday {
		return nil
	}
	return []benchmark.DailyRate{benchmark.NewDailyRate(d, mustID(shared.ParsePercentage("0.050788")))}
}

func (s *publishedSource) takeAsked() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}

func daysOf(rates benchmark.DailyRates) []string {
	var days []string
	rates.Each(func(r benchmark.DailyRate) { days = append(days, r.Day().String()) })
	return days
}

func TestBenchmarkRates(t *testing.T) {
	db := postgrestest.New(t)
	source := &publishedSource{}
	stored := persistence.NewBenchmarkRates(db, source)

	tests := []struct {
		name      string
		period    shared.DateRange
		wantAsked []string
		wantDays  []string
	}{
		{
			name:      "should ask the source for the whole period the first time",
			period:    span(day(time.December, 2), day(time.December, 4)),
			wantAsked: []string{"2026-12-02..2026-12-04"},
			wantDays:  []string{"2026-12-02", "2026-12-03", "2026-12-04"},
		},
		{
			name:     "should serve the stored days without asking again",
			period:   span(day(time.December, 3), day(time.December, 4)),
			wantDays: []string{"2026-12-03", "2026-12-04"},
		},
		{
			name:      "should ask only for the days after the last stored day",
			period:    span(day(time.December, 3), day(time.December, 8)),
			wantAsked: []string{"2026-12-05..2026-12-08"},
			wantDays:  []string{"2026-12-03", "2026-12-04", "2026-12-07", "2026-12-08"},
		},
		{
			name:      "should ask only for the days before the first stored day",
			period:    span(day(time.November, 30), day(time.December, 3)),
			wantAsked: []string{"2026-11-30..2026-12-01"},
			wantDays:  []string{"2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03"},
		},
		{
			name:      "should ask for both ends in one request",
			period:    span(day(time.November, 27), day(time.December, 10)),
			wantAsked: []string{"2026-11-27..2026-11-29", "2026-12-09..2026-12-10"},
			wantDays: []string{
				"2026-11-27", "2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04",
				"2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10",
			},
		},
		{
			name:      "should ask from the last stored day on for a period after it, leaving no hole",
			period:    span(day(time.December, 16), day(time.December, 17)),
			wantAsked: []string{"2026-12-11..2026-12-17"},
			wantDays:  []string{"2026-12-16", "2026-12-17"},
		},
		{
			name:      "should ask up to the first stored day for a period before it, leaving no hole",
			period:    span(day(time.November, 23), day(time.November, 24)),
			wantAsked: []string{"2026-11-23..2026-11-26"},
			wantDays:  []string{"2026-11-23", "2026-11-24"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := stored.DailyRates(t.Context(), tt.period)
			if err != nil {
				t.Fatalf("DailyRates() error = %v", err)
			}
			if diff := cmp.Diff(tt.wantAsked, source.takeAsked()); diff != "" {
				t.Errorf("asked the source (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantDays, daysOf(got)); diff != "" {
				t.Errorf("DailyRates() days (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should keep the published rate exactly", func(t *testing.T) {
		got, _ := stored.DailyRates(t.Context(), span(day(time.December, 2), day(time.December, 2)))
		var rates []shared.Rate
		got.Each(func(r benchmark.DailyRate) { rates = append(rates, r.Rate()) })
		if want := []shared.Rate{mustID(shared.NewRate(50788, 100_000_000))}; !cmp.Equal(want, rates) {
			t.Errorf("rates = %v, want %v", rates, want)
		}
	})
	t.Run("should name the benchmark of the source", func(t *testing.T) {
		if got := stored.Name(); got != "CDI" {
			t.Errorf("Name() = %q, want CDI", got)
		}
	})
	t.Run("should answer unavailable when the source fails for missing days", func(t *testing.T) {
		source.failed = true
		defer func() { source.failed = false }()
		_, err := stored.DailyRates(t.Context(), span(day(time.December, 18), day(time.December, 21)))
		if !errors.Is(err, benchmark.ErrUnavailable) {
			t.Errorf("DailyRates() error = %v, want ErrUnavailable", err)
		}
		source.takeAsked()
	})
	t.Run("should not need the source for stored days", func(t *testing.T) {
		source.failed = true
		defer func() { source.failed = false }()
		if _, err := stored.DailyRates(t.Context(), span(day(time.December, 1), day(time.December, 4))); err != nil {
			t.Errorf("DailyRates() error = %v, want nil", err)
		}
	})
}
