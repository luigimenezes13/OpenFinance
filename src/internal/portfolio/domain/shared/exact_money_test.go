package shared_test

import (
	"errors"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func mustMoney(money shared.Money, err error) shared.Money {
	if err != nil {
		panic(err)
	}
	return money
}

func TestExactMoneyRounded(t *testing.T) {
	tests := []struct {
		name   string
		amount shared.ExactMoney
		want   int64
	}{
		{"should keep whole cents", shared.BRL.Cents(1000).Exact(), 1000},
		{"should round 1000 x 1/3 = 333.33 down to 333", shared.BRL.Cents(1000).Exact().Grow(mustRate(shared.NewRate(1, 3))), 333},
		{"should round 1000 x 2/3 = 666.67 up to 667", shared.BRL.Cents(1000).Exact().Grow(mustRate(shared.NewRate(2, 3))), 667},
		{"should round the half 5 x 1/2 = 2.5 to the even 2", shared.BRL.Cents(5).Exact().Grow(mustRate(shared.NewRate(1, 2))), 2},
		{"should round the half 7 x 1/2 = 3.5 to the even 4", shared.BRL.Cents(7).Exact().Grow(mustRate(shared.NewRate(1, 2))), 4},
		{"should round the negative half -5 x 1/2 = -2.5 to the even -2", shared.BRL.Cents(-5).Exact().Grow(mustRate(shared.NewRate(1, 2))), -2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.amount.Rounded()
			if got.Cents() != tt.want || !got.IsIn(shared.BRL) {
				t.Errorf("Rounded() = %v, want %d BRL", got, tt.want)
			}
		})
	}
}

func TestExactMoneyPlus(t *testing.T) {
	t.Run("should add whole cents to a fraction: 1000 x 1/3 + 100 = 433.33, rounded 433", func(t *testing.T) {
		got, err := shared.BRL.Cents(1000).Exact().Grow(mustRate(shared.NewRate(1, 3))).Plus(shared.BRL.Cents(100))
		if err != nil || got.Rounded().Cents() != 433 {
			t.Errorf("Plus() = %v, %v, want 433", got.Rounded(), err)
		}
	})
	t.Run("should refuse another currency", func(t *testing.T) {
		if _, err := shared.BRL.Cents(1).Exact().Plus(shared.USD.Cents(1)); !errors.Is(err, shared.ErrCurrencyMismatch) {
			t.Errorf("Plus(USD) error = %v, want ErrCurrencyMismatch", err)
		}
	})
}

func TestMoneySubtract(t *testing.T) {
	t.Run("should subtract 1000 - 250 = 750", func(t *testing.T) {
		got, err := shared.BRL.Cents(1000).Subtract(shared.BRL.Cents(250))
		if err != nil || got != mustMoney(shared.NewMoney(750, shared.BRL)) {
			t.Errorf("Subtract() = %v, %v, want 750 BRL", got, err)
		}
	})
	t.Run("should refuse another currency", func(t *testing.T) {
		if _, err := shared.BRL.Cents(1).Subtract(shared.USD.Cents(1)); !errors.Is(err, shared.ErrCurrencyMismatch) {
			t.Errorf("Subtract(USD) error = %v, want ErrCurrencyMismatch", err)
		}
	})
}

func TestExactMoneyRoundedDown(t *testing.T) {
	tests := []struct {
		name   string
		amount shared.ExactMoney
		want   int64
	}{
		{"should keep whole cents", shared.BRL.Cents(1000).Exact(), 1000},
		{"should round 1000 x 2/3 = 666.67 down to 666", shared.BRL.Cents(1000).Exact().Grow(mustRate(shared.NewRate(2, 3))), 666},
		{"should round 77879 x 0.2 = 15575.8 down to 15575", shared.BRL.Cents(77879).Exact().Grow(mustRate(shared.NewRate(1, 5))), 15575},
		{"should round the half 7 x 1/2 = 3.5 down to 3", shared.BRL.Cents(7).Exact().Grow(mustRate(shared.NewRate(1, 2))), 3},
		{"should round a fraction below one cent down to zero", shared.BRL.Cents(1).Exact().Grow(mustRate(shared.NewRate(1, 5))), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.amount.RoundedDown()
			if got.Cents() != tt.want || !got.IsIn(shared.BRL) {
				t.Errorf("RoundedDown() = %v, want %d BRL", got, tt.want)
			}
		})
	}
}
