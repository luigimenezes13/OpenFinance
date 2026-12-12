package fee_test

import (
	"errors"
	"testing"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestSemesterOf(t *testing.T) {
	tests := []struct {
		name     string
		day      shared.Date
		wantCode string
		wantFrom shared.Date
		wantTo   shared.Date
	}{
		{"should put january 1 in the first semester", on(2026, time.January, 1), "2026-H1", on(2026, time.January, 1), on(2026, time.June, 30)},
		{"should put june 30 in the first semester", on(2026, time.June, 30), "2026-H1", on(2026, time.January, 1), on(2026, time.June, 30)},
		{"should put july 1 in the second semester", on(2026, time.July, 1), "2026-H2", on(2026, time.July, 1), on(2026, time.December, 31)},
		{"should put december 31 in the second semester", on(2026, time.December, 31), "2026-H2", on(2026, time.July, 1), on(2026, time.December, 31)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fee.SemesterOf(tt.day)
			period := got.Period()
			if got.Code() != tt.wantCode || !period.From().Equal(tt.wantFrom) || !period.To().Equal(tt.wantTo) {
				t.Errorf("SemesterOf(%v) = %s from %v to %v, want %s from %v to %v", tt.day, got, period.From(), period.To(), tt.wantCode, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestSemesterNext(t *testing.T) {
	tests := []struct {
		name string
		code string
		want string
	}{
		{"should follow the first semester with the second of the same year", "2026-H1", "2026-H2"},
		{"should follow the second semester with the first of the next year", "2026-H2", "2027-H1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := must(fee.ParseSemester(tt.code)).Next().Code(); got != tt.want {
				t.Errorf("Next() of %s = %s, want %s", tt.code, got, tt.want)
			}
		})
	}
}

func TestSemesterIsClosedOn(t *testing.T) {
	second := fee.SemesterOf(on(2026, time.December, 11))
	tests := []struct {
		name  string
		today shared.Date
		want  bool
	}{
		{"should be open on its first day", on(2026, time.July, 1), false},
		{"should be open on its last day", on(2026, time.December, 31), false},
		{"should be closed on the day after its last day", on(2027, time.January, 1), true},
		{"should be open before it starts", on(2026, time.March, 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := second.IsClosedOn(tt.today); got != tt.want {
				t.Errorf("IsClosedOn(%v) = %v, want %v", tt.today, got, tt.want)
			}
		})
	}
}

func TestParseSemester(t *testing.T) {
	t.Run("should read the code it writes", func(t *testing.T) {
		if got := must(fee.ParseSemester("2027-H2")); got != fee.SemesterOf(on(2027, time.October, 5)) {
			t.Errorf("ParseSemester(2027-H2) = %s, want 2027-H2", got)
		}
	})
	for _, code := range []string{"", "2026-H3", "2026-H0", "2026H1", "26-H1", "2026-h1", "2026-H1 "} {
		t.Run("should refuse "+code, func(t *testing.T) {
			if _, err := fee.ParseSemester(code); !errors.Is(err, fee.ErrSemester) {
				t.Errorf("ParseSemester(%q) error = %v, want ErrSemester", code, err)
			}
		})
	}
}
