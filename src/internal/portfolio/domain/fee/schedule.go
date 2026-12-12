package fee

import "github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"

// Schedule is the terms of the fee: the share of the benchmark that the
// portfolio has to beat, and the rate taken of what it beats it by.
type Schedule struct {
	benchmarkShare shared.Rate
	rate           shared.Rate
}

// NewSchedule refuses a share below 100% of the benchmark, because a fee
// over less than the whole index is not allowed (Res. CVM 175, Anexo I, art.
// 28, § 1º, II), and a rate outside 0% to 100%.
func NewSchedule(benchmarkShare, rate shared.Rate) (Schedule, error) {
	if benchmarkShare.IsLessThan(shared.OneRate()) {
		return Schedule{}, ErrBenchmarkShare
	}
	if rate.IsLessThan(shared.ZeroRate()) || rate.IsGreaterThan(shared.OneRate()) {
		return Schedule{}, ErrFeeRate
	}
	return Schedule{benchmarkShare: benchmarkShare, rate: rate}, nil
}

// DefaultSchedule is 20% of what exceeds 100% of the CDI.
func DefaultSchedule() Schedule {
	fifth, _ := shared.NewRate(1, 5)
	return Schedule{benchmarkShare: shared.OneRate(), rate: fifth}
}

func (s Schedule) BenchmarkShare() shared.Rate { return s.benchmarkShare }

func (s Schedule) Rate() shared.Rate { return s.rate }
