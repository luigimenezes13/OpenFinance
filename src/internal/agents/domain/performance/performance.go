// Package performance is what the agents read about the past return of a
// portfolio against its benchmark, through the port Reader. It only reads
// what happened: it never projects nor promises a return.
package performance

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

var (
	ErrNotMeasurable = errors.New("o retorno da carteira não pode ser medido nesse período")
	ErrWindow        = errors.New("janela inválida: o fim vem antes do início")
	ErrReturn        = errors.New("retorno inválido")
)

// Reader compares the return of the portfolio of an investor with its
// benchmark over a window. A portfolio without a position in the window is
// ErrNotMeasurable.
type Reader interface {
	Compare(ctx context.Context, investor user.ID, window Window) (Comparison, error)
}

// Day is a calendar day, without time of day nor zone.
type Day struct {
	value time.Time
}

// DayOf is the calendar day of instant in UTC, the zone of the days of the
// portfolio.
func DayOf(instant time.Time) Day {
	utc := instant.UTC()
	return Day{value: time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)}
}

func (d Day) Time() time.Time { return d.value }

func (d Day) AddDays(days int) Day { return Day{value: d.value.AddDate(0, 0, days)} }

func (d Day) After(other Day) bool { return d.value.After(other.value) }

func (d Day) IsZero() bool { return d.value.IsZero() }

func (d Day) String() string { return d.value.Format(time.DateOnly) }

// Window is the days from From to To, both included.
type Window struct {
	from Day
	to   Day
}

func NewWindow(from, to Day) (Window, error) {
	if from.After(to) {
		return Window{}, ErrWindow
	}
	return Window{from: from, to: to}, nil
}

// WindowEndingOn is the window of the given number of days that ends on end.
func WindowEndingOn(end Day, days int) Window {
	return Window{from: end.AddDays(-days), to: end}
}

func (w Window) From() Day { return w.from }

func (w Window) To() Day { return w.to }

var decimalText = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Return is an exact ratio over a period: 0.01 is 1%.
type Return struct {
	ratio *big.Rat
}

// ParseReturn reads a plain decimal, such as "0.00420000", exactly.
func ParseReturn(text string) (Return, error) {
	if !decimalText.MatchString(text) {
		return Return{}, fmt.Errorf("%w: %q", ErrReturn, text)
	}
	ratio, _ := new(big.Rat).SetString(text)
	return Return{ratio: ratio}, nil
}

// Ratio returns a copy, so the caller cannot change the return.
func (r Return) Ratio() *big.Rat { return new(big.Rat).Set(r.value()) }

func (r Return) IsBelow(other Return) bool { return r.value().Cmp(other.value()) < 0 }

func (r Return) value() *big.Rat {
	if r.ratio == nil {
		return new(big.Rat)
	}
	return r.ratio
}
