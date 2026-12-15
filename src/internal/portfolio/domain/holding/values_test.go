package holding_test

import (
	"errors"
	"testing"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestParseKind(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		want    holding.Kind
		wantErr error
	}{
		{"should know fixed income", "fixed_income", holding.FixedIncome, nil},
		{"should know mutual funds", "mutual_fund", holding.MutualFund, nil},
		{"should know equities", "equity", holding.Equity, nil},
		{"should know ETFs", "etf", holding.ETF, nil},
		{"should know pensions", "pension", holding.Pension, nil},
		{"should know structured notes", "structured_note", holding.StructuredNote, nil},
		{"should know the other kind", "other", holding.OtherKind, nil},
		{"should refuse an unknown kind", "crypto", holding.Kind{}, holding.ErrKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := holding.ParseKind(tt.code)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("ParseKind(%q) = %v, %v, want %v, %v", tt.code, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestMovementKindFlowSign(t *testing.T) {
	tests := []struct {
		name string
		code string
		want int
	}{
		{"should add a contribution to the flow", "contribution", 1},
		{"should add a transfer in to the flow", "transfer_in", 1},
		{"should subtract a withdrawal from the flow", "withdrawal", -1},
		{"should subtract paid income from the flow", "income", -1},
		{"should subtract a transfer out from the flow", "transfer_out", -1},
		{"should leave tax out of the flow", "tax", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, err := holding.ParseMovementKind(tt.code)
			if err != nil {
				t.Fatalf("ParseMovementKind(%q) error = %v", tt.code, err)
			}
			if got := kind.FlowSign(); got != tt.want {
				t.Errorf("%s FlowSign() = %d, want %d", tt.code, got, tt.want)
			}
		})
	}
	t.Run("should refuse an unknown movement kind", func(t *testing.T) {
		if _, err := holding.ParseMovementKind("fee"); !errors.Is(err, holding.ErrMovementKind) {
			t.Errorf("ParseMovementKind(fee) error = %v, want %v", err, holding.ErrMovementKind)
		}
	})
}

func TestNewPositionSnapshot(t *testing.T) {
	day := shared.DateOf(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
	tests := []struct {
		name    string
		gross   shared.Money
		net     shared.Money
		taxes   shared.Money
		wantErr error
	}{
		{"should accept a position in one currency", brl(t, 1000), brl(t, 950), brl(t, 50), nil},
		{"should accept a position worth zero", brl(t, 0), brl(t, 0), brl(t, 0), nil},
		{"should refuse values in different currencies", brl(t, 1000), usd(t, 950), brl(t, 50), shared.ErrCurrencyMismatch},
		{"should refuse a negative value", brl(t, 1000), brl(t, -1), brl(t, 50), holding.ErrNegativePosition},
		{"should refuse negative taxes", brl(t, 1000), brl(t, 950), brl(t, -50), holding.ErrNegativePosition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := holding.NewPositionSnapshot(day, tt.gross, tt.net, tt.taxes)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewPositionSnapshot(%v, %v, %v) error = %v, want %v", tt.gross, tt.net, tt.taxes, err, tt.wantErr)
			}
		})
	}
}

func TestNewMovement(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		reference string
		kind      holding.MovementKind
		amount    shared.Money
		wantErr   error
	}{
		{"should accept a contribution", "mv-1", holding.Contribution, brl(t, 100), nil},
		{"should refuse a zero amount", "mv-1", holding.Contribution, brl(t, 0), holding.ErrMovementAmount},
		{"should refuse a negative amount", "mv-1", holding.Withdrawal, brl(t, -100), holding.ErrMovementAmount},
		{"should refuse an empty reference", " ", holding.Contribution, brl(t, 100), holding.ErrMovementReference},
		{"should refuse a movement without kind", "mv-1", holding.MovementKind{}, brl(t, 100), holding.ErrMovementKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := holding.NewMovement(tt.reference, tt.kind, tt.amount, at)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NewMovement(%q, %v, %v) error = %v, want %v", tt.reference, tt.kind, tt.amount, err, tt.wantErr)
			}
		})
	}
}

func brl(t *testing.T, cents int64) shared.Money {
	t.Helper()
	return money(t, cents, shared.BRL)
}

func usd(t *testing.T, cents int64) shared.Money {
	t.Helper()
	return money(t, cents, shared.USD)
}

func money(t *testing.T, cents int64, currency shared.Currency) shared.Money {
	t.Helper()
	m, err := shared.NewMoney(cents, currency)
	if err != nil {
		t.Fatalf("NewMoney(%d, %v) error = %v", cents, currency, err)
	}
	return m
}
