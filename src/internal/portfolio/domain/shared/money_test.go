package shared_test

import (
	"errors"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestParseCurrency(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		want    shared.Currency
		wantErr error
	}{
		{"should accept the real", "BRL", shared.BRL, nil},
		{"should accept the dollar", "USD", shared.USD, nil},
		{"should refuse lower case", "brl", shared.Currency{}, shared.ErrCurrency},
		{"should refuse an empty code", "", shared.Currency{}, shared.ErrCurrency},
		{"should refuse a currency it does not know", "EUR", shared.Currency{}, shared.ErrCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shared.ParseCurrency(tt.code)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("ParseCurrency(%q) = %v, %v, want %v, %v", tt.code, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestNewMoney(t *testing.T) {
	tests := []struct {
		name      string
		cents     int64
		currency  shared.Currency
		wantCents int64
		wantErr   error
	}{
		{"should keep the cents", 12345, shared.BRL, 12345, nil},
		{"should keep a negative amount", -1, shared.USD, -1, nil},
		{"should refuse money without currency", 10, shared.Currency{}, 0, shared.ErrCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shared.NewMoney(tt.cents, tt.currency)
			if got.Cents() != tt.wantCents || !errors.Is(err, tt.wantErr) {
				t.Errorf("NewMoney(%d, %v) = %d, %v, want %d, %v", tt.cents, tt.currency, got.Cents(), err, tt.wantCents, tt.wantErr)
			}
		})
	}
}

func TestMoneyAdd(t *testing.T) {
	tests := []struct {
		name    string
		left    shared.Money
		right   shared.Money
		want    shared.Money
		wantErr error
	}{
		{"should sum the cents", money(t, 150, shared.BRL), money(t, -50, shared.BRL), money(t, 100, shared.BRL), nil},
		{"should refuse another currency", money(t, 150, shared.BRL), money(t, 50, shared.USD), shared.Money{}, shared.ErrCurrencyMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.left.Add(tt.right)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("%v.Add(%v) = %v, %v, want %v, %v", tt.left, tt.right, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestMoneySigns(t *testing.T) {
	tests := []struct {
		name         string
		money        shared.Money
		wantZero     bool
		wantNegative bool
		wantPositive bool
	}{
		{"should tell zero", money(t, 0, shared.BRL), true, false, false},
		{"should tell negative", money(t, -1, shared.BRL), false, true, false},
		{"should tell positive", money(t, 1, shared.BRL), false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := []bool{tt.money.IsZero(), tt.money.IsNegative(), tt.money.IsPositive()}
			want := []bool{tt.wantZero, tt.wantNegative, tt.wantPositive}
			if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("%v zero, negative, positive = %v, want %v", tt.money, got, want)
			}
		})
	}
}

func TestZeroMoney(t *testing.T) {
	t.Run("should be zero in the currency", func(t *testing.T) {
		got := shared.ZeroMoney(shared.USD)
		if !got.IsZero() || got.Currency() != shared.USD {
			t.Errorf("ZeroMoney(USD) = %v, want zero in USD", got)
		}
	})
}

func money(t *testing.T, cents int64, currency shared.Currency) shared.Money {
	t.Helper()
	m, err := shared.NewMoney(cents, currency)
	if err != nil {
		t.Fatalf("NewMoney(%d, %v) error = %v", cents, currency, err)
	}
	return m
}
