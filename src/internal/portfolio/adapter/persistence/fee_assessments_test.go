package persistence_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

var feeOptions = cmp.Options{
	cmp.Comparer(func(a, b shared.Rate) bool { return a.Equal(b) }),
	cmp.Comparer(func(a, b shared.Date) bool { return a.Equal(b) }),
	cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) }),
	cmp.AllowUnexported(shared.Money{}, shared.Currency{}, shared.InvestorID{}, fee.ID{}, fee.Semester{}, fee.Schedule{}, fee.HighWaterMark{}),
}

// feeInput is a portfolio worth 3.00, then 10.00 at the end of 2026-H1 and
// 11.00 at the end of 2026-H2, so its index is 10/3 and 11/3: ratios that no
// decimal holds, against a CDI of 0.050788% on a few days, the last one after
// the end of 2026-H2.
func feeInput() fee.Input {
	cdb := mustID(holding.NewID(uuid.New()))
	var positions []holding.RecordedPosition
	for _, v := range []struct {
		day   shared.Date
		cents int64
	}{{day(time.January, 2), 300}, {day(time.June, 30), 1000}, {day(time.December, 30), 1100}} {
		positions = append(positions, holding.RecordedPosition{Holding: cdb, Snapshot: mustID(holding.NewPositionSnapshot(v.day, brl(v.cents), brl(v.cents), brl(0)))})
	}
	cdi := mustID(shared.ParsePercentage("0.050788"))
	return fee.Input{
		Portfolio: mustID(performance.Track(positions, nil)),
		Benchmark: "CDI",
		Rates: benchmark.NewDailyRates(
			benchmark.NewDailyRate(day(time.March, 2), cdi),
			benchmark.NewDailyRate(day(time.March, 3), cdi),
			benchmark.NewDailyRate(day(time.September, 1), cdi),
			benchmark.NewDailyRate(shared.DateOf(time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC)), cdi),
		),
	}
}

var assessedAt = time.Date(2027, time.January, 4, 12, 0, 0, 0, time.UTC)

func assessFee(t *testing.T, investor shared.InvestorID, progress fee.Progress) *fee.Assessment {
	t.Helper()
	assessment, err := fee.Assess(mustID(fee.NewID(uuid.New())), investor, progress, feeInput(), fee.DefaultSchedule(), fee.ChargingDisabled{}, assessedAt)
	if err != nil {
		t.Fatalf("Assess() error = %v", err)
	}
	return assessment
}

func mementosOf(assessments fee.Assessments) []fee.Memento {
	var mementos []fee.Memento
	assessments.Each(func(a *fee.Assessment) { mementos = append(mementos, a.Memento()) })
	return mementos
}

func TestFeeAssessments(t *testing.T) {
	db := postgrestest.New(t)
	repository := persistence.NewFeeAssessments(db)
	ana := mustID(shared.NewInvestorID(uuid.New()))
	bia := mustID(shared.NewInvestorID(uuid.New()))
	first := assessFee(t, ana, fee.FirstProgress(day(time.January, 2)))
	second := assessFee(t, ana, first.Progress())
	other := assessFee(t, bia, fee.FirstProgress(day(time.January, 2)))
	for _, a := range []*fee.Assessment{second, other, first} {
		if err := repository.Add(t.Context(), a); err != nil {
			t.Fatalf("Add(%s) error = %v", a.Semester(), err)
		}
	}

	t.Run("should list the assessments of the investor in semester order, with every ratio exact", func(t *testing.T) {
		got := mustID(repository.ByInvestor(t.Context(), ana))
		want := []fee.Memento{first.Memento(), second.Memento()}
		if diff := cmp.Diff(want, mementosOf(got), feeOptions); diff != "" {
			t.Errorf("ByInvestor() mismatch (-want +got):\n%s", diff)
		}
		if index := first.Memento().MarkAfter.Index(); !index.Equal(mustID(shared.NewRate(10, 3))) {
			t.Errorf("mark after the first semester = %s, want exactly 10/3", index.Exact())
		}
	})
	t.Run("should find the latest assessment of the investor", func(t *testing.T) {
		got, err := repository.Latest(t.Context(), ana)
		if err != nil {
			t.Fatalf("Latest() error = %v", err)
		}
		if diff := cmp.Diff(second.Memento(), got.Memento(), feeOptions); diff != "" {
			t.Errorf("Latest() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should find no latest assessment of an investor never assessed", func(t *testing.T) {
		if _, err := repository.Latest(t.Context(), mustID(shared.NewInvestorID(uuid.New()))); !errors.Is(err, fee.ErrNoAssessment) {
			t.Errorf("Latest() error = %v, want ErrNoAssessment", err)
		}
	})
	t.Run("should refuse a second assessment of the same semester", func(t *testing.T) {
		again := assessFee(t, ana, fee.FirstProgress(day(time.January, 2)))
		if err := repository.Add(t.Context(), again); !errors.Is(err, fee.ErrAlreadyAssessed) {
			t.Errorf("Add() error = %v, want ErrAlreadyAssessed", err)
		}
	})
	t.Run("should store nothing due", func(t *testing.T) {
		var due, calculated int64
		err := db.QueryRowContext(t.Context(), `SELECT sum(due_amount), sum(calculated_amount) FROM portfolio_fee_assessments`).Scan(&due, &calculated)
		if err != nil || due != 0 || calculated == 0 {
			t.Errorf("stored due %d and calculated %d, %v, want nothing due of a calculated fee", due, calculated, err)
		}
	})

	refusals := []struct {
		name   string
		change string
	}{
		{"should refuse to store an amount due while charging is disabled", `UPDATE portfolio_fee_assessments SET due_amount = 1`},
		{"should refuse a charging policy other than disabled", `UPDATE portfolio_fee_assessments SET charging = 'enabled'`},
		{"should refuse a mark rounded to a decimal that is not a ratio", `UPDATE portfolio_fee_assessments SET mark_after_index = '3.33333333'`},
		{"should refuse a semester that is not a code", `UPDATE portfolio_fee_assessments SET semester = '2026-2'`},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := db.ExecContext(t.Context(), tt.change); err == nil {
				t.Errorf("%s succeeded, want the table to refuse it", tt.change)
			}
		})
	}
}
