package listfeeassessments_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listfeeassessments"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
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

func on(year int, month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(year, month, number, 0, 0, 0, 0, time.UTC))
}

var (
	ana        = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	bia        = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000b1")))
	assessedAt = time.Date(2026, time.July, 2, 9, 0, 0, 0, time.UTC)
)

// publishedOnJuly1 is a rate of zero on july 1 2026: every rate of 2026-H1 is
// published, and the factor stays 1.
var publishedOnJuly1 = benchmark.NewDailyRates(benchmark.NewDailyRate(on(2026, time.July, 1), shared.ZeroRate()))

func assessedFirstHalf(t *testing.T, assessments *memory.FeeAssessments) {
	t.Helper()
	cdb := must(holding.NewID(uuid.New()))
	var positions []holding.RecordedPosition
	for day, cents := range map[shared.Date]int64{on(2026, time.January, 2): 1_000_000, on(2026, time.June, 30): 1_100_000} {
		amount := shared.BRL.Cents(cents)
		positions = append(positions, holding.RecordedPosition{Holding: cdb, Snapshot: must(holding.NewPositionSnapshot(day, amount, amount, shared.BRL.Cents(0)))})
	}
	series := must(performance.Track(positions, nil))
	assessment := must(fee.Assess(must(fee.NewID(uuid.New())), ana, fee.FirstProgress(series.TrackedSince()), fee.Input{Portfolio: series, Benchmark: "CDI", Rates: publishedOnJuly1}, fee.DefaultSchedule(), fee.ChargingDisabled{}, assessedAt))
	if err := assessments.Add(t.Context(), assessment); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
}

func TestList(t *testing.T) {
	assessments := &memory.FeeAssessments{}
	assessedFirstHalf(t, assessments)
	lister := listfeeassessments.New(assessments, fee.ChargingDisabled{})

	t.Run("should list the assessments of the investor, with nothing due", func(t *testing.T) {
		got := must(lister.List(t.Context(), ana))
		want := view.FeeAssessments{Charging: "disabled", Assessments: []view.FeeAssessment{{
			Semester: "2026-H1", From: on(2026, time.January, 1).Time(), To: on(2026, time.June, 30).Time(), Currency: "BRL",
			PortfolioValue: 1_100_000, Index: "1.10000000",
			HighWaterMark: view.HighWaterMark{Index: "1.00000000", Day: on(2026, time.January, 2).Time()},
			Benchmark:     view.FeeBenchmark{Name: "CDI", Share: "1.00000000", Factor: "1.00000000"},
			Excess:        100_000, FeeRate: "0.20000000", CalculatedFee: 20_000, DueFee: 0, Charging: "disabled",
			HighWaterMarkAfter: view.HighWaterMark{Index: "1.10000000", Day: on(2026, time.June, 30).Time()},
			AssessedAt:         assessedAt,
		}}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("List() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should list nothing for an investor never assessed", func(t *testing.T) {
		got := must(lister.List(t.Context(), bia))
		if diff := cmp.Diff(view.FeeAssessments{Charging: "disabled", Assessments: []view.FeeAssessment{}}, got); diff != "" {
			t.Errorf("List() mismatch (-want +got):\n%s", diff)
		}
	})
}
