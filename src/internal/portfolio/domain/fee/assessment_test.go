package fee_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func mark(index shared.Rate, day shared.Date) fee.HighWaterMark {
	return must(fee.NewHighWaterMark(index, day))
}

func semester(code string) fee.Semester {
	return must(fee.ParseSemester(code))
}

// assessInOrder assesses count semesters from the first tracked day, each one
// from the progress the previous one left.
func assessInOrder(t *testing.T, input fee.Input, schedule fee.Schedule, count int) []*fee.Assessment {
	t.Helper()
	progress := fee.FirstProgress(input.Portfolio.TrackedSince())
	var assessed []*fee.Assessment
	for range count {
		assessment, err := fee.Assess(must(fee.NewID(uuid.New())), ana, progress, input, schedule, fee.ChargingDisabled{}, afterH2)
		if err != nil {
			t.Fatalf("Assess(%s) error = %v", progress.Semester(), err)
		}
		assessed = append(assessed, assessment)
		progress = assessment.Progress()
	}
	return assessed
}

func withoutIdentity(m fee.Memento) fee.Memento {
	m.ID = fee.ID{}
	return m
}

func TestAssess(t *testing.T) {
	brl := shared.BRL.Cents
	h1 := fee.Memento{
		Investor: ana, Semester: semester("2026-H1"), Schedule: fee.DefaultSchedule(), Benchmark: "CDI",
		MarkBefore: mark(rate("1"), on(2026, time.January, 2)), ValuedOn: on(2026, time.June, 30),
		PortfolioValue: brl(1_100_000), Index: rate("1.1"), BenchmarkFactor: rate("1.05"),
		Excess: brl(50_000), Calculated: brl(10_000), MarkAfter: mark(rate("1.1"), on(2026, time.June, 30)),
		Charging: "disabled", AssessedAt: afterH2,
	}
	h2 := fee.Memento{
		Investor: ana, Semester: semester("2026-H2"), Schedule: fee.DefaultSchedule(), Benchmark: "CDI",
		MarkBefore: mark(rate("1.1"), on(2026, time.June, 30)), ValuedOn: on(2026, time.December, 30),
		PortfolioValue: brl(1_120_000), Index: rate("1.12"), BenchmarkFactor: rate("1.03"),
		Excess: brl(0), Calculated: brl(0), MarkAfter: mark(rate("1.1"), on(2026, time.June, 30)),
		Charging: "disabled", AssessedAt: afterH2,
	}
	next := fee.Memento{
		Investor: ana, Semester: semester("2027-H1"), Schedule: fee.DefaultSchedule(), Benchmark: "CDI",
		MarkBefore: mark(rate("1.1"), on(2026, time.June, 30)), ValuedOn: on(2027, time.June, 30),
		PortfolioValue: brl(1_200_000), Index: rate("1.2"), BenchmarkFactor: rate("1.0403"),
		Excess: brl(55_670), Calculated: brl(11_134), MarkAfter: mark(rate("1.2"), on(2027, time.June, 30)),
		Charging: "disabled", AssessedAt: afterH2,
	}
	assessed := assessInOrder(t, threeSemesters(), fee.DefaultSchedule(), 3)
	tests := []struct {
		name string
		got  fee.Memento
		want fee.Memento
	}{
		{"should charge 20% of the gain above the CDI: mark 1 x 1.05 = 1.05; 11000.00 x (1 - 1.05/1.10) = 500.00; fee 100.00; the mark rises to 1.10 on june 30", assessed[0].Memento(), h1},
		{"should find no fee below the mark: 1.10 x 1.03 = 1.133 > 1.12, and the mark stays at 1.10 on june 30", assessed[1].Memento(), h2},
		{"should compound the old mark since its own day: 1.10 x 1.03 x 1.01 = 1.14433; 12000.00 - 10000.00 x 1.14433 = 556.70; fee 111.34", assessed[2].Memento(), next},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, withoutIdentity(tt.got), compareValues); diff != "" {
				t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAssessCalculation(t *testing.T) {
	brl := shared.BRL.Cents
	firstHalf := func(valuations ...valuation) fee.Input {
		return fee.Input{Portfolio: track(valuations...), Benchmark: "CDI", Rates: published(
			cdi(on(2026, time.February, 2), "0.01"),
			cdi(on(2026, time.February, 3), "0.01"),
			cdi(on(2026, time.June, 20), "0.5"),
			publishedAfterwards,
		)}
	}
	tests := []struct {
		name          string
		input         fee.Input
		schedule      fee.Schedule
		wantFactor    shared.Rate
		wantExcess    shared.Money
		wantFee       shared.Money
		wantMarkAfter fee.HighWaterMark
	}{
		{
			"should compound 110% of each daily rate: 1.011 x 1.011 = 1.022121; 11000.00 - 10221.21 = 778.79; 20% = 155.758, rounded down to 155.75 in favour of the investor",
			firstHalf(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 19), 1_100_000}),
			must(fee.NewSchedule(rate("1.1"), rate("0.2"))),
			rate("1.022121"), brl(77_879), brl(15_575), mark(rate("1.1"), on(2026, time.June, 19)),
		},
		{
			"should compound 100% of each daily rate: 1.01 x 1.01 = 1.0201; 11000.00 - 10201.00 = 799.00; 20% = 159.80",
			firstHalf(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 19), 1_100_000}),
			fee.DefaultSchedule(),
			rate("1.0201"), brl(79_900), brl(15_980), mark(rate("1.1"), on(2026, time.June, 19)),
		},
		{
			"should value the portfolio at the last valuation on or before the end of the semester, and compound the benchmark only up to it",
			firstHalf(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 19), 1_100_000}, valuation{on(2026, time.July, 1), 900_000}),
			fee.DefaultSchedule(),
			rate("1.0201"), brl(79_900), brl(15_980), mark(rate("1.1"), on(2026, time.June, 19)),
		},
		{
			"should keep the mark when the fee rounds down to zero: 10000.01 x (1 - 1/1.000001) = 0.01; 20% = 0.002, rounded down to 0",
			fee.Input{Portfolio: track(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 30), 1_000_001}), Benchmark: "CDI", Rates: published(publishedAfterwards)},
			fee.DefaultSchedule(),
			rate("1"), brl(1), brl(0), mark(rate("1"), on(2026, time.January, 2)),
		},
		{
			"should find no excess when the portfolio only matches the benchmark: 1.0201 = 1.0201",
			firstHalf(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 19), 1_020_100}),
			fee.DefaultSchedule(),
			rate("1.0201"), brl(0), brl(0), mark(rate("1"), on(2026, time.January, 2)),
		},
		{
			"should find no excess when the portfolio lost money",
			firstHalf(valuation{on(2026, time.January, 2), 1_000_000}, valuation{on(2026, time.June, 19), 900_000}),
			fee.DefaultSchedule(),
			rate("1.0201"), brl(0), brl(0), mark(rate("1"), on(2026, time.January, 2)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := assessInOrder(t, tt.input, tt.schedule, 1)[0].Memento()
			want := struct {
				Factor      shared.Rate
				Excess, Fee shared.Money
				MarkAfter   fee.HighWaterMark
			}{tt.wantFactor, tt.wantExcess, tt.wantFee, tt.wantMarkAfter}
			gotValues := struct {
				Factor      shared.Rate
				Excess, Fee shared.Money
				MarkAfter   fee.HighWaterMark
			}{got.BenchmarkFactor, got.Excess, got.Calculated, got.MarkAfter}
			if diff := cmp.Diff(want, gotValues, compareValues); diff != "" {
				t.Errorf("Assess() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAssessRefuses(t *testing.T) {
	trackedFromJuly := fee.Input{Portfolio: track(valuation{on(2026, time.July, 2), 1_000_000}), Benchmark: "CDI", Rates: published(publishedAfterwards)}
	publishedUpToTheEnd := threeSemesters()
	publishedUpToTheEnd.Rates = published(cdi(on(2026, time.March, 2), "0.05"), cdi(on(2026, time.June, 30), "0.001"))
	publishedOnTheNextDay := threeSemesters()
	publishedOnTheNextDay.Rates = published(cdi(on(2026, time.March, 2), "0.05"), cdi(on(2026, time.July, 1), "0.001"))
	tests := []struct {
		name       string
		id         fee.ID
		investor   shared.InvestorID
		progress   fee.Progress
		input      fee.Input
		assessedAt time.Time
		wantErr    error
	}{
		{"should refuse the semester in progress", assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), time.Date(2026, time.June, 30, 23, 59, 0, 0, time.UTC), fee.ErrSemesterOpen},
		{"should tell the semester is open on its last day in UTC, even when it is already the next day elsewhere", assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), time.Date(2026, time.July, 1, 1, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60)), fee.ErrSemesterOpen},
		{"should refuse a semester whose benchmark has no rate published after its last day yet, since a rate of the semester may still be missing", assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), publishedUpToTheEnd, afterH2, fee.ErrBenchmarkNotPublished},
		{"should not take a rate published after the day of the assessment", assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC), fee.ErrBenchmarkNotPublished},
		{"should refuse a semester that ended before the portfolio was tracked", assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), trackedFromJuly, afterH2, fee.ErrSemesterNotTracked},
		{"should refuse an assessment without id", fee.ID{}, ana, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), afterH2, shared.ErrIdentity},
		{"should refuse an assessment without investor", assessmentID, shared.InvestorID{}, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), afterH2, shared.ErrIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fee.Assess(tt.id, tt.investor, tt.progress, tt.input, fee.DefaultSchedule(), fee.ChargingDisabled{}, tt.assessedAt)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Assess() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
	t.Run("should assess the semester on the day after it ends, once the benchmark published a rate on that day", func(t *testing.T) {
		if _, err := fee.Assess(assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), publishedOnTheNextDay, fee.DefaultSchedule(), fee.ChargingDisabled{}, time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Errorf("Assess() error = %v, want nil", err)
		}
	})
}

func TestAssessmentProgress(t *testing.T) {
	assessed := assessInOrder(t, threeSemesters(), fee.DefaultSchedule(), 3)
	tests := []struct {
		name         string
		assessment   *fee.Assessment
		wantSemester string
		wantMark     fee.HighWaterMark
	}{
		{"should go on to the next semester from the mark that the fee raised", assessed[0], "2026-H2", mark(rate("1.1"), on(2026, time.June, 30))},
		{"should go on from the same mark when there was no fee", assessed[1], "2027-H1", mark(rate("1.1"), on(2026, time.June, 30))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.assessment.Progress()
			if got.Semester().Code() != tt.wantSemester {
				t.Errorf("Progress().Semester() = %s, want %s", got.Semester(), tt.wantSemester)
			}
			if diff := cmp.Diff(tt.wantMark, got.Mark(), compareValues); diff != "" {
				t.Errorf("Progress().Mark() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should start the first semester tracked from index 1 on the first tracked day", func(t *testing.T) {
		got := fee.FirstProgress(on(2026, time.March, 3))
		if got.Semester().Code() != "2026-H1" {
			t.Errorf("FirstProgress().Semester() = %s, want 2026-H1", got.Semester())
		}
		if diff := cmp.Diff(mark(rate("1"), on(2026, time.March, 3)), got.Mark(), compareValues); diff != "" {
			t.Errorf("FirstProgress().Mark() mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestProgressPending(t *testing.T) {
	progress := fee.FirstProgress(on(2026, time.March, 3))
	tests := []struct {
		name       string
		today      shared.Date
		wantDue    bool
		wantPeriod shared.DateRange
	}{
		{"should be due once its semester is closed, asking the benchmark from the day of the mark up to today", on(2027, time.February, 1), true, must(shared.NewDateRange(on(2026, time.March, 3), on(2027, time.February, 1)))},
		{"should not be due while its semester is open", on(2026, time.June, 30), false, shared.DateRange{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := progress.IsDueOn(tt.today); got != tt.wantDue {
				t.Fatalf("IsDueOn(%v) = %v, want %v", tt.today, got, tt.wantDue)
			}
			got, err := progress.PendingPeriod(tt.today)
			if tt.wantDue && (err != nil || !got.From().Equal(tt.wantPeriod.From()) || !got.To().Equal(tt.wantPeriod.To())) {
				t.Errorf("PendingPeriod(%v) = %v..%v, %v, want %v..%v", tt.today, got.From(), got.To(), err, tt.wantPeriod.From(), tt.wantPeriod.To())
			}
		})
	}
}

func TestProgressIsReadyOn(t *testing.T) {
	progress := fee.FirstProgress(on(2026, time.March, 3))
	tests := []struct {
		name  string
		today shared.Date
		rates benchmark.DailyRates
		want  bool
	}{
		{"should not be ready while the semester is open, even with later rates", on(2026, time.June, 30), published(cdi(on(2026, time.June, 30), "0.001")), false},
		{"should not be ready with rates published only up to the last business day of the semester", on(2026, time.July, 6), published(cdi(on(2026, time.June, 30), "0.001")), false},
		{"should not be ready without any rate published", on(2026, time.July, 6), published(), false},
		{"should be ready once a rate is published on a day after the last day of the semester", on(2026, time.July, 6), published(cdi(on(2026, time.June, 30), "0.001"), cdi(on(2026, time.July, 1), "0.001")), true},
		{"should not count a rate published after today", on(2026, time.July, 6), published(cdi(on(2026, time.July, 7), "0.001")), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := progress.IsReadyOn(tt.today, tt.rates); got != tt.want {
				t.Errorf("IsReadyOn(%v) = %v, want %v", tt.today, got, tt.want)
			}
		})
	}
}

func TestAssessRecordsPerformanceFeeAssessed(t *testing.T) {
	t.Run("should record that the fee of the semester was assessed, calculated but not due", func(t *testing.T) {
		assessment := must(fee.Assess(assessmentID, ana, fee.FirstProgress(on(2026, time.January, 2)), threeSemesters(), fee.DefaultSchedule(), fee.ChargingDisabled{}, afterH2))

		recorded := assessment.RecordedEvents()

		if len(recorded) != 1 {
			t.Fatalf("recorded %d events, want 1", len(recorded))
		}
		got, ok := recorded[0].(fee.PerformanceFeeAssessed)
		if !ok {
			t.Fatalf("recorded %T, want PerformanceFeeAssessed", recorded[0])
		}
		want := []any{"PerformanceFeeAssessed", afterH2, assessmentID, ana, "2026-H1", shared.BRL.Cents(10_000), shared.BRL.Cents(0), "disabled"}
		gotFields := []any{got.Name(), got.OccurredAt(), got.Assessment(), got.Investor(), got.Semester().Code(), got.Calculated(), got.Due(), got.Charging()}
		if diff := cmp.Diff(want, gotFields, compareValues); diff != "" {
			t.Errorf("PerformanceFeeAssessed mismatch (-want +got):\n%s", diff)
		}
		if again := assessment.RecordedEvents(); len(again) != 0 {
			t.Errorf("recorded %d events again, want none", len(again))
		}
	})
}

func TestAssessmentMemento(t *testing.T) {
	t.Run("should bring back the assessment it stored, without recording an event", func(t *testing.T) {
		stored := assessInOrder(t, threeSemesters(), fee.DefaultSchedule(), 1)[0].Memento()

		got := must(fee.FromMemento(stored))

		if diff := cmp.Diff(stored, got.Memento(), compareValues); diff != "" {
			t.Errorf("FromMemento().Memento() mismatch (-want +got):\n%s", diff)
		}
		if recorded := got.RecordedEvents(); len(recorded) != 0 {
			t.Errorf("recorded %d events, want none", len(recorded))
		}
	})
	t.Run("should refuse a charging policy it does not know", func(t *testing.T) {
		stored := assessInOrder(t, threeSemesters(), fee.DefaultSchedule(), 1)[0].Memento()
		stored.Charging = "enabled"
		if _, err := fee.FromMemento(stored); !errors.Is(err, fee.ErrChargingPolicy) {
			t.Errorf("FromMemento(enabled) error = %v, want ErrChargingPolicy", err)
		}
	})
}

// TestNothingIsEverDue states the invariant of this context: the performance
// fee is calculated and never charged, so no assessment, new or stored, owes
// anything, however large its calculated fee.
func TestNothingIsEverDue(t *testing.T) {
	huge := fee.Input{Portfolio: track(valuation{on(2026, time.January, 2), 100}, valuation{on(2026, time.June, 30), 1_000_000_000_000}), Benchmark: "CDI", Rates: published(publishedAfterwards)}
	inputs := map[string]fee.Input{"three semesters": threeSemesters(), "a portfolio that grew ten billion times": huge}
	for name, input := range inputs {
		for _, assessment := range assessInOrder(t, input, must(fee.NewSchedule(rate("1"), rate("1"))), 1) {
			t.Run("should owe nothing of the fee calculated over "+name, func(t *testing.T) {
				stored := must(fee.FromMemento(assessment.Memento()))
				if !assessment.Calculated().IsPositive() {
					t.Fatalf("Calculated() = %v, want a fee to owe nothing of", assessment.Calculated())
				}
				if !assessment.Due().IsZero() || !stored.Due().IsZero() {
					t.Errorf("Due() = %v, stored Due() = %v, want zero", assessment.Due(), stored.Due())
				}
			})
		}
	}
}
