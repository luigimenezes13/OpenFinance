package performance_test

import (
	"errors"
	"testing"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func december(day int) performance.Day {
	return performance.DayOf(time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC))
}

func TestDayOf(t *testing.T) {
	t.Run("should take the calendar day in UTC", func(t *testing.T) {
		late := time.Date(2026, time.December, 11, 23, 30, 0, 0, time.FixedZone("BRT", -3*3600))
		if got := performance.DayOf(late).String(); got != "2026-12-12" {
			t.Errorf("DayOf() = %s, want 2026-12-12", got)
		}
	})
}

func TestWindowEndingOn(t *testing.T) {
	t.Run("should end on the day and start the given number of days before", func(t *testing.T) {
		window := performance.WindowEndingOn(december(11), 30)
		if window.From().String() != "2026-11-11" || window.To().String() != "2026-12-11" {
			t.Errorf("WindowEndingOn() = %s to %s, want 2026-11-11 to 2026-12-11", window.From(), window.To())
		}
	})
	t.Run("should refuse a window that ends before it starts", func(t *testing.T) {
		if _, err := performance.NewWindow(december(11), december(10)); !errors.Is(err, performance.ErrWindow) {
			t.Errorf("NewWindow() error = %v, want %v", err, performance.ErrWindow)
		}
	})
}

func TestParseReturn(t *testing.T) {
	for _, text := range []string{"0.00420000", "-0.15", "0", "1.01"} {
		t.Run("should read the decimal "+text+" exactly", func(t *testing.T) {
			got := must(performance.ParseReturn(text))
			if got.Ratio().FloatString(8) == "" {
				t.Errorf("ParseReturn(%q) = %v", text, got)
			}
		})
	}
	for _, text := range []string{"", "1,01", "1e-3", "abc", "0.1.2"} {
		t.Run("should refuse what is not a plain decimal, such as "+text, func(t *testing.T) {
			if _, err := performance.ParseReturn(text); !errors.Is(err, performance.ErrReturn) {
				t.Errorf("ParseReturn(%q) error = %v, want %v", text, err, performance.ErrReturn)
			}
		})
	}
	t.Run("should keep its ratio from changes to a copy", func(t *testing.T) {
		got := must(performance.ParseReturn("0.5"))
		got.Ratio().SetInt64(9)
		if got.Ratio().FloatString(1) != "0.5" {
			t.Errorf("Ratio() = %s, want 0.5", got.Ratio().FloatString(1))
		}
	})
}

func TestComparison(t *testing.T) {
	requested := performance.WindowEndingOn(december(11), 30)
	whole := must(performance.NewWindow(december(1).AddDays(-30), december(11)))
	late := must(performance.NewWindow(december(1), december(11)))

	tests := []struct {
		name           string
		measured       performance.Window
		portfolio      string
		benchmark      string
		publishedUntil performance.Day
		covers         bool
		trails         bool
	}{
		{"should cover a window measured from its start, with the benchmark published", whole, "0.0042", "0.0101", december(10), true, true},
		{"should not cover a window the portfolio started after", late, "0.0042", "0.0101", december(10), false, true},
		{"should not cover a window without a published rate of the benchmark", whole, "0.0042", "0", performance.Day{}, false, false},
		{"should not trail a benchmark it beat", whole, "0.0200", "0.0101", december(10), true, false},
		{"should not trail a benchmark it matched", whole, "0.0101", "0.0101", december(10), true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := performance.NewComparison(tt.measured, must(performance.ParseReturn(tt.portfolio)), "CDI", must(performance.ParseReturn(tt.benchmark)), tt.publishedUntil)
			if c.Covers(requested) != tt.covers || c.PortfolioTrailsBenchmark() != tt.trails {
				t.Errorf("Covers() = %v, PortfolioTrailsBenchmark() = %v, want %v, %v", c.Covers(requested), c.PortfolioTrailsBenchmark(), tt.covers, tt.trails)
			}
		})
	}
}
