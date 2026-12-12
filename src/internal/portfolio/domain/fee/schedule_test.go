package fee_test

import (
	"errors"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestNewSchedule(t *testing.T) {
	tests := []struct {
		name    string
		share   shared.Rate
		rate    shared.Rate
		wantErr error
	}{
		{"should accept 100% of the benchmark", rate("1"), rate("0.2"), nil},
		{"should accept 110% of the benchmark", rate("1.1"), rate("0.2"), nil},
		{"should refuse 99.99% of the benchmark, below the whole index (art. 28, § 1º, II)", rate("0.9999"), rate("0.2"), fee.ErrBenchmarkShare},
		{"should refuse no benchmark at all", rate("0"), rate("0.2"), fee.ErrBenchmarkShare},
		{"should accept a rate of zero", rate("1"), rate("0"), nil},
		{"should accept a rate of 100%", rate("1"), rate("1"), nil},
		{"should refuse a negative rate", rate("1"), rate("-0.01"), fee.ErrFeeRate},
		{"should refuse a rate above 100%", rate("1"), rate("1.01"), fee.ErrFeeRate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := fee.NewSchedule(tt.share, tt.rate); !errors.Is(err, tt.wantErr) {
				t.Errorf("NewSchedule(%v, %v) error = %v, want %v", tt.share, tt.rate, err, tt.wantErr)
			}
		})
	}
}

func TestDefaultSchedule(t *testing.T) {
	t.Run("should take 20% of what exceeds 100% of the benchmark", func(t *testing.T) {
		got := fee.DefaultSchedule()
		if !got.BenchmarkShare().Equal(rate("1")) || !got.Rate().Equal(rate("0.2")) {
			t.Errorf("DefaultSchedule() = %v of the benchmark, %v of the excess, want 1 and 0.2", got.BenchmarkShare(), got.Rate())
		}
	})
}
