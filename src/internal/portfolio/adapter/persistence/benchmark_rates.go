package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// BenchmarkRates keeps the published rates of a benchmark in the database and
// asks source only for the days before the first or after the last stored
// day. A published rate never changes, so a stored day is never asked again.
type BenchmarkRates struct {
	db     *sql.DB
	source benchmark.Benchmark
}

var _ benchmark.Benchmark = (*BenchmarkRates)(nil)

func NewBenchmarkRates(db *sql.DB, source benchmark.Benchmark) *BenchmarkRates {
	return &BenchmarkRates{db: db, source: source}
}

func (b *BenchmarkRates) Name() string { return b.source.Name() }

func (b *BenchmarkRates) DailyRates(ctx context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	stored, err := b.coverage(ctx)
	if err != nil {
		return benchmark.DailyRates{}, err
	}
	for _, missing := range stored.missingFrom(period) {
		if err := b.fetch(ctx, missing); err != nil {
			return benchmark.DailyRates{}, err
		}
	}
	return b.stored(ctx, period)
}

func (b *BenchmarkRates) coverage(ctx context.Context) (coverage, error) {
	var first, last sql.NullTime
	err := b.db.QueryRowContext(ctx, `SELECT min(day), max(day) FROM benchmark_rates WHERE benchmark = $1`, b.Name()).Scan(&first, &last)
	if err != nil {
		return coverage{}, fmt.Errorf("select benchmark coverage: %w", err)
	}
	return coverage{first: shared.DateOf(first.Time), last: shared.DateOf(last.Time), known: first.Valid}, nil
}

func (b *BenchmarkRates) fetch(ctx context.Context, missing shared.DateRange) error {
	fetched, err := b.source.DailyRates(ctx, missing)
	if err != nil {
		return err
	}
	return b.keep(ctx, fetched)
}

func (b *BenchmarkRates) keep(ctx context.Context, rates benchmark.DailyRates) error {
	var failed error
	rates.Each(func(r benchmark.DailyRate) {
		failed = firstError(failed, func() error { return b.keepOne(ctx, r) })
	})
	return failed
}

func (b *BenchmarkRates) keepOne(ctx context.Context, r benchmark.DailyRate) error {
	text, err := exactDecimal(r.Rate())
	if err != nil {
		return err
	}
	_, err = b.db.ExecContext(ctx, `
		INSERT INTO benchmark_rates (benchmark, day, daily_rate) VALUES ($1, $2, $3::numeric)
		ON CONFLICT (benchmark, day) DO NOTHING`,
		b.Name(), r.Day().Time(), text)
	if err != nil {
		return fmt.Errorf("insert benchmark rate: %w", err)
	}
	return nil
}

func (b *BenchmarkRates) stored(ctx context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	rows, err := b.db.QueryContext(ctx, `
		SELECT day, daily_rate::text FROM benchmark_rates
		WHERE benchmark = $1 AND day BETWEEN $2 AND $3 ORDER BY day`,
		b.Name(), period.From().Time(), period.To().Time())
	if err != nil {
		return benchmark.DailyRates{}, fmt.Errorf("select benchmark rates: %w", err)
	}
	rates, err := collect(rows, scanDailyRate)
	return benchmark.NewDailyRates(rates...), err
}

func scanDailyRate(scan func(...any) error) (benchmark.DailyRate, error) {
	var (
		day  time.Time
		text string
	)
	if err := scan(&day, &text); err != nil {
		return benchmark.DailyRate{}, err
	}
	rate, err := shared.ParseRate(text)
	return benchmark.NewDailyRate(shared.DateOf(day), rate), err
}

func exactDecimal(rate shared.Rate) (string, error) {
	ratio := rate.Ratio()
	places, exact := ratio.FloatPrec()
	if !exact {
		return "", fmt.Errorf("rate %s has no exact decimal", ratio.RatString())
	}
	return ratio.FloatString(places), nil
}

func firstError(failed error, next func() error) error {
	if failed != nil {
		return failed
	}
	return next()
}
