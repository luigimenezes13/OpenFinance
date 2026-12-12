// Package shared has the value objects that every aggregate of the portfolio uses.
package shared

import (
	"errors"
	"fmt"
)

var (
	ErrCurrency         = errors.New("moeda inválida")
	ErrCurrencyMismatch = errors.New("moeda diferente da posição")
)

// Currency is an ISO 4217 code that the portfolio knows.
type Currency struct {
	code string
}

var (
	BRL = Currency{"BRL"}
	USD = Currency{"USD"}
)

var knownCurrencies = map[string]Currency{BRL.code: BRL, USD.code: USD}

func ParseCurrency(code string) (Currency, error) {
	currency, known := knownCurrencies[code]
	if !known {
		return Currency{}, fmt.Errorf("%w: %q", ErrCurrency, code)
	}
	return currency, nil
}

func (c Currency) Code() string { return c.code }

func (c Currency) String() string { return c.code }

func (c Currency) isKnown() bool {
	_, known := knownCurrencies[c.code]
	return known
}

// Money is an amount in cents of one currency.
type Money struct {
	cents    int64
	currency Currency
}

func NewMoney(cents int64, currency Currency) (Money, error) {
	if !currency.isKnown() {
		return Money{}, ErrCurrency
	}
	return Money{cents: cents, currency: currency}, nil
}

func ZeroMoney(currency Currency) Money {
	return Money{currency: currency}
}

func (m Money) Cents() int64 { return m.cents }

func (m Money) Currency() Currency { return m.currency }

func (m Money) IsZero() bool { return m.cents == 0 }

func (m Money) IsNegative() bool { return m.cents < 0 }

func (m Money) IsPositive() bool { return m.cents > 0 }

func (m Money) IsIn(currency Currency) bool { return m.currency == currency }

func (m Money) Add(other Money) (Money, error) {
	if other.currency != m.currency {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{cents: m.cents + other.cents, currency: m.currency}, nil
}

func (m Money) String() string {
	return fmt.Sprintf("%d %s", m.cents, m.currency)
}
