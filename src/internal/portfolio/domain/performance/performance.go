// Package performance measures the past return of a portfolio, weighted by
// time, and compares it with a benchmark. It measures only what happened: it
// never projects nor promises a return.
package performance

import (
	"errors"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var ErrNotTracked = errors.New("a carteira não tem posição em reais sincronizada até essa data: o retorno existe a partir da primeira sincronização")

// Requested is the period an investor asked for. Without a start it starts
// with no day, so the measured period opens at the first tracked day; without
// an end it ends today.
func Requested(from, to, today shared.Date) (shared.DateRange, error) {
	if to.IsZero() {
		return shared.NewDateRange(from, today)
	}
	return shared.NewDateRange(from, to)
}
