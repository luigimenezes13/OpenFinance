package pluggyprovider

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

var purchaseDate = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

func postedTransaction(transactionType string, amount json.Number) pluggy.Transaction {
	return pluggy.Transaction{
		ID:           "tx-1",
		Description:  "Card purchase",
		CurrencyCode: "BRL",
		Amount:       amount,
		Date:         purchaseDate,
		Type:         transactionType,
		Status:       "POSTED",
	}
}

func TestToProviderTransaction(t *testing.T) {
	t.Parallel()

	directions := []struct {
		name  string
		input pluggy.Transaction
		cents int64
	}{
		{name: "should make a DEBIT negative", input: postedTransaction("DEBIT", "10.00"), cents: -1000},
		{name: "should keep a CREDIT positive", input: postedTransaction("CREDIT", "10.00"), cents: 1000},
		{name: "should take the direction from the type when a card CREDIT comes with a negative amount", input: postedTransaction("CREDIT", "-10.00"), cents: 1000},
		{name: "should take the direction from the type when a DEBIT comes with a negative amount", input: postedTransaction("DEBIT", "-10.00"), cents: -1000},
	}

	for _, testCase := range directions {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			translated, err := toProviderTransaction(testCase.input, "BRL")

			require.NoError(t, err)
			assert.Equal(t, testCase.cents, translated.AmountInCents)
		})
	}

	settlements := []struct {
		name       string
		status     string
		settlement string
	}{
		{name: "should translate POSTED into settled", status: "POSTED", settlement: openfinance.SettlementSettled},
		{name: "should translate PENDING into pending", status: "PENDING", settlement: openfinance.SettlementPending},
	}

	for _, testCase := range settlements {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			input := postedTransaction("DEBIT", "10.00")
			input.Status = testCase.status

			translated, err := toProviderTransaction(input, "BRL")

			require.NoError(t, err)
			assert.Equal(t, testCase.settlement, translated.Settlement)
		})
	}

	t.Run("should refuse an unknown status instead of guessing", func(t *testing.T) {
		t.Parallel()

		input := postedTransaction("DEBIT", "10.00")
		input.Status = "REVERSED"

		_, err := toProviderTransaction(input, "BRL")

		require.ErrorIs(t, err, errUntranslatable)
	})

	t.Run("should refuse an unknown type instead of guessing", func(t *testing.T) {
		t.Parallel()

		_, err := toProviderTransaction(postedTransaction("TRANSFER", "10.00"), "BRL")

		require.ErrorIs(t, err, errUntranslatable)
	})

	t.Run("should let a PENDING transaction thirty days ahead through with its date intact", func(t *testing.T) {
		t.Parallel()

		scheduledFor := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)
		input := postedTransaction("DEBIT", "250.00")
		input.Status = "PENDING"
		input.Date = scheduledFor

		translated, err := toProviderTransaction(input, "BRL")

		require.NoError(t, err)
		assert.Equal(t, openfinance.SettlementPending, translated.Settlement)
		assert.True(t, scheduledFor.Equal(translated.OccurredAt), "the future date is the aggregate's decision")
		assert.Equal(t, time.UTC, translated.OccurredAt.Location())
	})

	t.Run("should translate a USD purchase into BRL through amountInAccountCurrency", func(t *testing.T) {
		t.Parallel()

		inAccountCurrency := json.Number("52.30")
		input := postedTransaction("DEBIT", "10.00")
		input.CurrencyCode = "USD"
		input.AmountInAccountCurrency = &inAccountCurrency

		translated, err := toProviderTransaction(input, "BRL")

		require.NoError(t, err)
		assert.Equal(t, int64(-5230), translated.AmountInCents)
		assert.Equal(t, "BRL", translated.CurrencyCode)
	})

	t.Run("should carry the id, the description, the currency and the date", func(t *testing.T) {
		t.Parallel()

		translated, err := toProviderTransaction(postedTransaction("DEBIT", "10.00"), "BRL")

		require.NoError(t, err)
		assert.Equal(t, "tx-1", translated.ProviderTransactionID)
		assert.Equal(t, "Card purchase", translated.Description)
		assert.Equal(t, "BRL", translated.CurrencyCode)
		assert.True(t, purchaseDate.Equal(translated.OccurredAt))
	})

	t.Run("should refuse an amount it cannot read without rounding", func(t *testing.T) {
		t.Parallel()

		_, err := toProviderTransaction(postedTransaction("DEBIT", "10.001"), "BRL")

		require.ErrorIs(t, err, errUntranslatable)
	})
}

func TestToProviderBalance(t *testing.T) {
	t.Parallel()

	updatedAt := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	t.Run("should keep a BANK balance as it comes", func(t *testing.T) {
		t.Parallel()

		balance, err := toProviderBalance(pluggy.Account{ID: "acc-1", Type: "BANK", Balance: "1234.56", CurrencyCode: "BRL", UpdatedAt: updatedAt})

		require.NoError(t, err)
		assert.Equal(t, int64(123456), balance.AmountInCents)
		assert.Equal(t, "BRL", balance.CurrencyCode)
		assert.True(t, updatedAt.Equal(balance.AsOf))
	})

	t.Run("should turn an open CREDIT bill of 500.00 into a debt of -50000", func(t *testing.T) {
		t.Parallel()

		balance, err := toProviderBalance(pluggy.Account{ID: "acc-2", Type: "CREDIT", Balance: "500.00", CurrencyCode: "BRL", UpdatedAt: updatedAt})

		require.NoError(t, err)
		assert.Equal(t, int64(-50000), balance.AmountInCents)
	})

	t.Run("should refuse a balance without updatedAt, which could not be ordered against a newer one", func(t *testing.T) {
		t.Parallel()

		_, err := toProviderBalance(pluggy.Account{ID: "acc-1", Type: "BANK", Balance: "10.00", CurrencyCode: "BRL"})

		require.ErrorIs(t, err, errUntranslatable)
	})

	t.Run("should refuse an unknown account type", func(t *testing.T) {
		t.Parallel()

		_, err := toProviderBalance(pluggy.Account{ID: "acc-1", Type: "INVESTMENT", Balance: "10.00", CurrencyCode: "BRL", UpdatedAt: updatedAt})

		require.ErrorIs(t, err, errUntranslatable)
	})
}
