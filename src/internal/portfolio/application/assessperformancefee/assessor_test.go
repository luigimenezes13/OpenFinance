package assessperformancefee_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessperformancefee"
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
	ana       = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	bia       = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000b1")))
	cdb       = must(holding.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000c1")))
	december  = time.Date(2026, time.December, 11, 15, 0, 0, 0, time.UTC)
	march     = time.Date(2026, time.March, 1, 15, 0, 0, 0, time.UTC)
	firstDay  = on(2025, time.July, 1)
	secondEnd = on(2025, time.December, 31)
	firstEnd  = on(2026, time.June, 30)
)

func position(asOf shared.Date, net int64) holding.RecordedPosition {
	amount := shared.BRL.Cents(net)
	return holding.RecordedPosition{Holding: cdb, Snapshot: must(holding.NewPositionSnapshot(asOf, amount, amount, shared.BRL.Cents(0)))}
}

// history has ana tracked since july 1 2025: index 1.10 at the end of 2025
// and 1.05 at the end of the first half of 2026.
type history struct{}

func (history) Positions(_ context.Context, investor shared.InvestorID, period shared.DateRange) ([]holding.RecordedPosition, error) {
	if investor != ana {
		return nil, nil
	}
	var found []holding.RecordedPosition
	for _, p := range []holding.RecordedPosition{position(firstDay, 1_000_000), position(secondEnd, 1_100_000), position(firstEnd, 1_050_000)} {
		found = append(found, within(p, period)...)
	}
	return found, nil
}

func within(p holding.RecordedPosition, period shared.DateRange) []holding.RecordedPosition {
	if p.Snapshot.AsOf().After(period.To()) {
		return nil
	}
	return []holding.RecordedPosition{p}
}

func (history) Movements(context.Context, shared.InvestorID, shared.DateRange) ([]holding.RecordedMovement, error) {
	return nil, nil
}

// cdi publishes 5% on october 1 2025, 0% on january 2 2026, 1% on march 2
// 2026 and 0% on july 1 2026, only the days of the period asked for, and none
// after publishedUntil when it is set; or it fails.
type cdi struct {
	asked          []string
	failed         bool
	publishedUntil shared.Date
}

func (b *cdi) Name() string { return "CDI" }

func (b *cdi) DailyRates(_ context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	b.asked = append(b.asked, period.From().String()+".."+period.To().String())
	if b.failed {
		return benchmark.DailyRates{}, benchmark.ErrUnavailable
	}
	var rates []benchmark.DailyRate
	for _, r := range []benchmark.DailyRate{
		benchmark.NewDailyRate(on(2025, time.October, 1), must(shared.ParseRate("0.05"))),
		benchmark.NewDailyRate(on(2026, time.January, 2), shared.ZeroRate()),
		benchmark.NewDailyRate(on(2026, time.March, 2), must(shared.ParseRate("0.01"))),
		benchmark.NewDailyRate(on(2026, time.July, 1), shared.ZeroRate()),
	} {
		rates = append(rates, b.publishedWithin(r, period)...)
	}
	return benchmark.NewDailyRates(rates...), nil
}

func (b *cdi) publishedWithin(r benchmark.DailyRate, period shared.DateRange) []benchmark.DailyRate {
	if r.Day().Before(period.From()) || r.Day().After(period.To()) {
		return nil
	}
	if !b.publishedUntil.IsZero() && r.Day().After(b.publishedUntil) {
		return nil
	}
	return []benchmark.DailyRate{r}
}

type fixture struct {
	assessments *memory.FeeAssessments
	benchmark   *cdi
	dispatcher  *memory.Dispatcher
}

func newFixture() fixture {
	return fixture{&memory.FeeAssessments{}, &cdi{}, &memory.Dispatcher{}}
}

func (f fixture) assessor(now time.Time) *assessperformancefee.Assessor {
	return assessperformancefee.New(assessperformancefee.Dependencies{
		History:     history{},
		Benchmark:   f.benchmark,
		Assessments: f.assessments,
		Schedule:    fee.DefaultSchedule(),
		Policy:      fee.ChargingDisabled{},
		Dispatcher:  f.dispatcher,
		Now:         func() time.Time { return now },
		NewID:       uuid.New,
	})
}

func secondHalfOf2025(assessedAt time.Time) view.FeeAssessment {
	return view.FeeAssessment{
		Semester: "2025-H2", From: on(2025, time.July, 1).Time(), To: secondEnd.Time(), Currency: "BRL",
		PortfolioValue: 1_100_000, Index: "1.10000000",
		HighWaterMark: view.HighWaterMark{Index: "1.00000000", Day: firstDay.Time()},
		Benchmark:     view.FeeBenchmark{Name: "CDI", Share: "1.00000000", Factor: "1.05000000"},
		Excess:        50_000, FeeRate: "0.20000000", CalculatedFee: 10_000, DueFee: 0, Charging: "disabled",
		HighWaterMarkAfter: view.HighWaterMark{Index: "1.10000000", Day: secondEnd.Time()},
		AssessedAt:         assessedAt,
	}
}

func firstHalfOf2026(assessedAt time.Time) view.FeeAssessment {
	return view.FeeAssessment{
		Semester: "2026-H1", From: on(2026, time.January, 1).Time(), To: firstEnd.Time(), Currency: "BRL",
		PortfolioValue: 1_050_000, Index: "1.05000000",
		HighWaterMark: view.HighWaterMark{Index: "1.10000000", Day: secondEnd.Time()},
		Benchmark:     view.FeeBenchmark{Name: "CDI", Share: "1.00000000", Factor: "1.01000000"},
		Excess:        0, FeeRate: "0.20000000", CalculatedFee: 0, DueFee: 0, Charging: "disabled",
		HighWaterMarkAfter: view.HighWaterMark{Index: "1.10000000", Day: secondEnd.Time()},
		AssessedAt:         assessedAt,
	}
}

func TestAssess(t *testing.T) {
	t.Run("should assess every closed semester from the first tracked one, in order, each from the mark the previous one left", func(t *testing.T) {
		f := newFixture()

		got, err := f.assessor(december).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		want := view.FeeAssessments{Charging: "disabled", Assessments: []view.FeeAssessment{secondHalfOf2025(december), firstHalfOf2026(december)}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"2025-07-01..2026-12-11"}, f.benchmark.asked); diff != "" {
			t.Errorf("asked the benchmark for (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"PerformanceFeeAssessed", "PerformanceFeeAssessed"}, f.dispatcher.Names()); diff != "" {
			t.Errorf("dispatched events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should store nothing and return the same list when nothing is pending", func(t *testing.T) {
		f := newFixture()
		first := must(f.assessor(december).Assess(t.Context(), ana))

		got, err := f.assessor(december.Add(time.Hour)).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("second Assess() error = %v", err)
		}
		if diff := cmp.Diff(first, got); diff != "" {
			t.Errorf("second Assess() mismatch (-first +second):\n%s", diff)
		}
		if len(f.benchmark.asked) != 1 || len(f.dispatcher.Names()) != 2 {
			t.Errorf("asked the benchmark %v and dispatched %v, want one request and two events in all", f.benchmark.asked, f.dispatcher.Names())
		}
	})
	t.Run("should go on from the latest assessment, compounding the benchmark from the day of its mark", func(t *testing.T) {
		f := newFixture()
		earlier := must(f.assessor(march).Assess(t.Context(), ana))
		if diff := cmp.Diff([]view.FeeAssessment{secondHalfOf2025(march)}, earlier.Assessments); diff != "" {
			t.Fatalf("Assess() in march mismatch (-want +got):\n%s", diff)
		}

		got, err := f.assessor(december).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		if diff := cmp.Diff([]view.FeeAssessment{secondHalfOf2025(march), firstHalfOf2026(december)}, got.Assessments); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"2025-07-01..2026-03-01", "2025-12-31..2026-12-11"}, f.benchmark.asked); diff != "" {
			t.Errorf("asked the benchmark for (-want +got):\n%s", diff)
		}
	})
	t.Run("should assess nothing, without an error, while the benchmark has published only up to the last business day of the semester", func(t *testing.T) {
		f := newFixture()
		f.benchmark.publishedUntil = secondEnd

		got, err := f.assessor(december).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		if diff := cmp.Diff(view.FeeAssessments{Charging: "disabled", Assessments: []view.FeeAssessment{}}, got); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
		if names := f.dispatcher.Names(); len(names) != 0 {
			t.Errorf("dispatched %v, want nothing", names)
		}
	})
	t.Run("should assess the semester once the benchmark published a rate on a later day", func(t *testing.T) {
		f := newFixture()
		f.benchmark.publishedUntil = on(2026, time.January, 2)

		got, err := f.assessor(december).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		if diff := cmp.Diff([]view.FeeAssessment{secondHalfOf2025(december)}, got.Assessments); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should assess the earlier pending semester and stop at the first whose rates are not all published, then pick it up later", func(t *testing.T) {
		f := newFixture()
		f.benchmark.publishedUntil = firstEnd

		got, err := f.assessor(december).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		if diff := cmp.Diff([]view.FeeAssessment{secondHalfOf2025(december)}, got.Assessments); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}

		f.benchmark.publishedUntil = shared.Date{}
		later := december.Add(24 * time.Hour)
		got, err = f.assessor(later).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("later Assess() error = %v", err)
		}
		if diff := cmp.Diff([]view.FeeAssessment{secondHalfOf2025(december), firstHalfOf2026(later)}, got.Assessments); diff != "" {
			t.Errorf("later Assess() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should assess nothing while the first tracked semester is open", func(t *testing.T) {
		f := newFixture()

		got, err := f.assessor(time.Date(2025, time.December, 31, 23, 0, 0, 0, time.UTC)).Assess(t.Context(), ana)

		if err != nil {
			t.Fatalf("Assess() error = %v", err)
		}
		if diff := cmp.Diff(view.FeeAssessments{Charging: "disabled", Assessments: []view.FeeAssessment{}}, got); diff != "" {
			t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
		}
		if len(f.benchmark.asked) != 0 {
			t.Errorf("asked the benchmark for %v, want nothing", f.benchmark.asked)
		}
	})

	tests := []struct {
		name     string
		investor shared.InvestorID
		failed   bool
		wantErr  error
	}{
		{"should refuse an investor without tracked positions", bia, false, performance.ErrNotTracked},
		{"should tell when the benchmark is unavailable, and store nothing", ana, true, benchmark.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.benchmark.failed = tt.failed
			if _, err := f.assessor(december).Assess(t.Context(), tt.investor); !errors.Is(err, tt.wantErr) {
				t.Errorf("Assess() error = %v, want %v", err, tt.wantErr)
			}
			if stored := must(f.assessments.ByInvestor(t.Context(), tt.investor)); stored.Count() != 0 {
				t.Errorf("stored %d assessments, want none", stored.Count())
			}
		})
	}
}
