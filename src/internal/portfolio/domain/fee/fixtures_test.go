package fee_test

import (
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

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

func rate(text string) shared.Rate {
	return must(shared.ParseRate(text))
}

func fraction(numerator, denominator int64) shared.Rate {
	return must(shared.NewRate(numerator, denominator))
}

var (
	ana          = must(shared.NewInvestorID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	cdb          = must(holding.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000c1")))
	assessmentID = must(fee.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000f1")))
	afterH2      = time.Date(2027, time.July, 5, 10, 0, 0, 0, time.UTC)
)

// valuation is the net value of the only holding of ana on a day, in cents.
type valuation struct {
	day   shared.Date
	cents int64
}

func track(valuations ...valuation) performance.Series {
	var positions []holding.RecordedPosition
	for _, v := range valuations {
		amount := shared.BRL.Cents(v.cents)
		snapshot := must(holding.NewPositionSnapshot(v.day, amount, amount, shared.BRL.Cents(0)))
		positions = append(positions, holding.RecordedPosition{Holding: cdb, Snapshot: snapshot})
	}
	return must(performance.Track(positions, nil))
}

func published(rates ...benchmark.DailyRate) benchmark.DailyRates {
	return benchmark.NewDailyRates(rates...)
}

func cdi(day shared.Date, text string) benchmark.DailyRate {
	return benchmark.NewDailyRate(day, rate(text))
}

// publishedAfterwards is a rate of zero on july 1 2027, after every semester
// assessed here, so their rates are certainly all published and the factors
// do not change.
var publishedAfterwards = cdi(on(2027, time.July, 1), "0")

// threeSemesters is worth 1.10 at the end of 2026-H1, 1.12 at the end of
// 2026-H2 and 1.20 at the end of 2027-H1, against a CDI of 5%, 3% and 1%.
func threeSemesters() fee.Input {
	return fee.Input{
		Portfolio: track(
			valuation{on(2026, time.January, 2), 1_000_000},
			valuation{on(2026, time.June, 30), 1_100_000},
			valuation{on(2026, time.December, 30), 1_120_000},
			valuation{on(2027, time.June, 30), 1_200_000},
		),
		Benchmark: "CDI",
		Rates: published(
			cdi(on(2026, time.March, 2), "0.05"),
			cdi(on(2026, time.September, 1), "0.03"),
			cdi(on(2027, time.March, 1), "0.01"),
			publishedAfterwards,
		),
	}
}

var compareValues = cmp.Options{
	cmp.Comparer(func(a, b shared.Rate) bool { return a.Equal(b) }),
	cmp.Comparer(func(a, b shared.Date) bool { return a.Equal(b) }),
	cmp.AllowUnexported(shared.Money{}, shared.Currency{}, shared.InvestorID{}, fee.ID{}, fee.Semester{}, fee.Schedule{}, fee.HighWaterMark{}),
}
