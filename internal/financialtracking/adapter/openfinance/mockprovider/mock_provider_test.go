package mockprovider_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/adapter/openfinance/mockprovider"
	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
)

func TestMockProvider(t *testing.T) {
	t.Parallel()

	t.Run("should report every transaction as settled so the import keeps today's behavior", func(t *testing.T) {
		t.Parallel()

		transactions, err := mockprovider.New().FetchTransactions(context.Background(), "mock-acc-1", time.Time{})

		require.NoError(t, err)
		require.NotEmpty(t, transactions)
		for _, transaction := range transactions {
			assert.Equal(t, openfinance.SettlementSettled, transaction.Settlement)
		}
	})
}
