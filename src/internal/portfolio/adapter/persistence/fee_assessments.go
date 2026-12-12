package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

// FeeAssessments stores the performance fee assessments. The due amount is
// written from the assessment, and the table refuses anything but zero.
type FeeAssessments struct {
	db *sql.DB
}

var _ fee.Repository = (*FeeAssessments)(nil)

func NewFeeAssessments(db *sql.DB) *FeeAssessments {
	return &FeeAssessments{db: db}
}

func (r *FeeAssessments) Add(ctx context.Context, a *fee.Assessment) error {
	m := a.Memento()
	result, err := postgres.Using(ctx, r.db).ExecContext(ctx, `
		INSERT INTO portfolio_fee_assessments (
			id, investor_id, semester, benchmark, benchmark_share, fee_rate, mark_index, mark_day,
			valued_on, portfolio_value, portfolio_index, benchmark_factor, excess_amount,
			calculated_amount, due_amount, charging, mark_after_index, mark_after_day, currency, assessed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
		ON CONFLICT (investor_id, semester) DO NOTHING`,
		m.ID.UUID(), m.Investor.UUID(), m.Semester.Code(), m.Benchmark,
		m.Schedule.BenchmarkShare().Exact(), m.Schedule.Rate().Exact(), m.MarkBefore.Index().Exact(), m.MarkBefore.Day().Time(),
		m.ValuedOn.Time(), m.PortfolioValue.Cents(), m.Index.Exact(), m.BenchmarkFactor.Exact(), m.Excess.Cents(),
		m.Calculated.Cents(), a.Due().Cents(), m.Charging, m.MarkAfter.Index().Exact(), m.MarkAfter.Day().Time(),
		m.PortfolioValue.Currency().Code(), m.AssessedAt)
	if err != nil {
		return fmt.Errorf("insert fee assessment: %w", err)
	}
	return requireOneRow(result, fee.ErrAlreadyAssessed)
}

const selectFeeAssessment = `
	SELECT id, investor_id, semester, benchmark, benchmark_share, fee_rate, mark_index, mark_day,
		valued_on, portfolio_value, portfolio_index, benchmark_factor, excess_amount,
		calculated_amount, charging, mark_after_index, mark_after_day, currency, assessed_at
	FROM portfolio_fee_assessments WHERE investor_id = $1 `

func (r *FeeAssessments) ByInvestor(ctx context.Context, investor shared.InvestorID) (fee.Assessments, error) {
	rows, err := postgres.Using(ctx, r.db).QueryContext(ctx, selectFeeAssessment+`ORDER BY semester`, investor.UUID())
	if err != nil {
		return fee.Assessments{}, fmt.Errorf("select fee assessments: %w", err)
	}
	found, err := collect(rows, scanFeeAssessment)
	if err != nil {
		return fee.Assessments{}, fmt.Errorf("select fee assessments: %w", err)
	}
	return fee.NewAssessments(found...), nil
}

func (r *FeeAssessments) Latest(ctx context.Context, investor shared.InvestorID) (*fee.Assessment, error) {
	found, err := scanFeeAssessment(postgres.Using(ctx, r.db).QueryRowContext(ctx, selectFeeAssessment+`ORDER BY semester DESC LIMIT 1`, investor.UUID()).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fee.ErrNoAssessment
	}
	if err != nil {
		return nil, fmt.Errorf("select latest fee assessment: %w", err)
	}
	return found, nil
}

// feeAssessmentRow is a row as the database has it, before it becomes the
// values of the domain.
type feeAssessmentRow struct {
	id, investor                                           uuid.UUID
	semester, benchmark, share, rate, markIndex            string
	markDay, valuedOn, markAfterDay                        time.Time
	portfolioValue, excess, calculated                     int64
	portfolioIndex, factor, charging, markAfterIndex, code string
	assessedAt                                             time.Time
}

func scanFeeAssessment(scan func(...any) error) (*fee.Assessment, error) {
	var row feeAssessmentRow
	err := scan(&row.id, &row.investor, &row.semester, &row.benchmark, &row.share, &row.rate, &row.markIndex, &row.markDay,
		&row.valuedOn, &row.portfolioValue, &row.portfolioIndex, &row.factor, &row.excess,
		&row.calculated, &row.charging, &row.markAfterIndex, &row.markAfterDay, &row.code, &row.assessedAt)
	if err != nil {
		return nil, err
	}
	m, err := row.memento()
	if err != nil {
		return nil, err
	}
	return fee.FromMemento(m)
}

func (row feeAssessmentRow) memento() (fee.Memento, error) {
	var reader valueReader
	currency := reader.currency(row.code)
	m := fee.Memento{
		ID:              readValue(&reader, fee.NewID, row.id),
		Investor:        readValue(&reader, shared.NewInvestorID, row.investor),
		Semester:        readValue(&reader, fee.ParseSemester, row.semester),
		Schedule:        reader.schedule(row.share, row.rate),
		Benchmark:       row.benchmark,
		MarkBefore:      reader.mark(row.markIndex, row.markDay),
		ValuedOn:        shared.DateOf(row.valuedOn),
		PortfolioValue:  currency.Cents(row.portfolioValue),
		Index:           readValue(&reader, shared.ParseExactRate, row.portfolioIndex),
		BenchmarkFactor: readValue(&reader, shared.ParseExactRate, row.factor),
		Excess:          currency.Cents(row.excess),
		Calculated:      currency.Cents(row.calculated),
		MarkAfter:       reader.mark(row.markAfterIndex, row.markAfterDay),
		Charging:        row.charging,
		AssessedAt:      row.assessedAt,
	}
	return m, reader.failed
}

// valueReader reads the values of a row and joins their errors, so a row is
// read in one pass and fails once.
type valueReader struct {
	failed error
}

func readValue[T, From any](reader *valueReader, read func(From) (T, error), from From) T {
	value, err := read(from)
	reader.failed = errors.Join(reader.failed, err)
	return value
}

func (reader *valueReader) currency(code string) shared.Currency {
	return readValue(reader, shared.ParseCurrency, code)
}

func (reader *valueReader) schedule(share, rate string) fee.Schedule {
	schedule, err := fee.NewSchedule(readValue(reader, shared.ParseExactRate, share), readValue(reader, shared.ParseExactRate, rate))
	reader.failed = errors.Join(reader.failed, err)
	return schedule
}

func (reader *valueReader) mark(index string, day time.Time) fee.HighWaterMark {
	mark, err := fee.NewHighWaterMark(readValue(reader, shared.ParseExactRate, index), shared.DateOf(day))
	reader.failed = errors.Join(reader.failed, err)
	return mark
}
