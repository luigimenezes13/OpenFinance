package shared_test

import (
	"errors"
	"testing"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestDateOf(t *testing.T) {
	saoPaulo := time.FixedZone("BRT", -3*60*60)
	tests := []struct {
		name    string
		instant time.Time
		want    time.Time
	}{
		{"should drop the time of day", time.Date(2026, 12, 11, 15, 4, 5, 6, time.UTC), time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)},
		{"should keep the calendar day of the instant's own zone", time.Date(2026, 12, 11, 23, 0, 0, 0, saoPaulo), time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shared.DateOf(tt.instant).Time()
			if !got.Equal(tt.want) {
				t.Errorf("DateOf(%v) = %v, want %v", tt.instant, got, tt.want)
			}
		})
	}
}

func TestDateComparison(t *testing.T) {
	earlier := shared.DateOf(time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC))
	later := shared.DateOf(time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC))
	tests := []struct {
		name  string
		got   bool
		want  bool
		about string
	}{
		{"should tell an earlier day", earlier.Before(later), true, "earlier.Before(later)"},
		{"should not tell a later day as earlier", later.Before(earlier), false, "later.Before(earlier)"},
		{"should not tell the same day as earlier", later.Before(later), false, "later.Before(later)"},
		{"should tell the same day", later.Equal(shared.DateOf(time.Date(2026, 12, 11, 22, 0, 0, 0, time.UTC))), true, "later.Equal(same day)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s = %v, want %v", tt.about, tt.got, tt.want)
			}
		})
	}
}

func TestNewDateRange(t *testing.T) {
	first := shared.DateOf(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	last := shared.DateOf(time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC))
	tests := []struct {
		name    string
		from    shared.Date
		to      shared.Date
		wantErr error
	}{
		{"should accept an ordered range", first, last, nil},
		{"should accept a single day", first, first, nil},
		{"should refuse a range that ends before it starts", last, first, shared.ErrDateRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shared.NewDateRange(tt.from, tt.to)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewDateRange(%v, %v) error = %v, want %v", tt.from, tt.to, err, tt.wantErr)
			}
			if err == nil && (!got.From().Equal(tt.from) || !got.To().Equal(tt.to)) {
				t.Errorf("NewDateRange(%v, %v) = %v..%v", tt.from, tt.to, got.From(), got.To())
			}
		})
	}
}

func TestDateCalendar(t *testing.T) {
	december31 := shared.DateOf(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	january1 := shared.DateOf(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	tests := []struct {
		name  string
		got   bool
		about string
	}{
		{"should move to the next day across a year", december31.AddDays(1).Equal(january1), "december31.AddDays(1) == january1"},
		{"should move back a day", january1.AddDays(-1).Equal(december31), "january1.AddDays(-1) == december31"},
		{"should tell a later day", january1.After(december31), "january1.After(december31)"},
		{"should not tell the same day as later", !january1.After(january1), "!january1.After(january1)"},
		{"should tell the zero value as no day", shared.Date{}.IsZero(), "Date{}.IsZero()"},
		{"should not tell a day as zero", !january1.IsZero(), "!january1.IsZero()"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.got {
				t.Errorf("%s is false", tt.about)
			}
		})
	}
}

func TestUntil(t *testing.T) {
	last := shared.DateOf(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
	t.Run("should start with no day and end on the given day", func(t *testing.T) {
		got := shared.Until(last)
		if !got.From().IsZero() || !got.To().Equal(last) {
			t.Errorf("Until(%v) = %v..%v, want the zero day..%v", last, got.From(), got.To(), last)
		}
	})
}
