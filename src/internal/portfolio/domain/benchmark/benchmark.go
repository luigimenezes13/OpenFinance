// Package benchmark is the index that the return of a portfolio is compared
// to: the CDI.
package benchmark

import (
	"context"
	"errors"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var ErrUnavailable = errors.New("o índice de referência está indisponível agora, tente de novo mais tarde")

// Benchmark publishes one rate per business day. A day without a published
// rate, such as a weekend, a holiday or a day not published yet, is simply
// absent from DailyRates.
type Benchmark interface {
	Name() string
	DailyRates(ctx context.Context, period shared.DateRange) (DailyRates, error)
}
