package pluggyprovider_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/adapter/openfinance/pluggyprovider"
	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

const creditCardJSON = `{"id":"card-1","type":"CREDIT","balance":500.00,"currencyCode":"BRL","updatedAt":"2026-11-30T12:00:00.000Z"}`

const firstPageJSON = `{"results":[{"id":"tx-1","description":"Foreign purchase","currencyCode":"USD","amount":10.00,"amountInAccountCurrency":52.3,"date":"2026-11-20T00:00:00.000Z","type":"DEBIT","status":"POSTED","providerId":null}],"next":"?accountId=card-1&after=cursor-2"}`

const lastPageJSON = `{"results":[{"id":"tx-2","description":"Refund","currencyCode":"BRL","amount":-42.31,"amountInAccountCurrency":null,"date":"2026-11-21T00:00:00.000Z","type":"CREDIT","status":"PENDING","providerId":null}],"next":null}`

const unreadablePageJSON = `{"results":[{"id":"tx-1","description":"Purchase","currencyCode":"BRL","amount":0.001,"date":"2026-11-20T00:00:00.000Z","type":"DEBIT","status":"POSTED"}],"next":null}`

func creditCardProvider(t *testing.T, pages map[string]string) *pluggyprovider.Provider {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"apiKey":"key-1"}`))
	})
	mux.HandleFunc("GET /accounts/card-1", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(creditCardJSON))
	})
	mux.HandleFunc("GET /v2/transactions", func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(pages[request.URL.Query().Get("after")]))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return pluggyprovider.New(pluggy.New(pluggy.Config{BaseURL: server.URL, ClientID: "test-client-id", ClientSecret: "test-client-secret"}))
}

func TestProviderImport(t *testing.T) {
	t.Parallel()

	t.Run("should fetch every page of a card and translate it into the port", func(t *testing.T) {
		t.Parallel()

		provider := creditCardProvider(t, map[string]string{"": firstPageJSON, "cursor-2": lastPageJSON})

		transactions, err := provider.FetchTransactions(context.Background(), "card-1", time.Time{})

		require.NoError(t, err)
		assert.Equal(t, []openfinance.ProviderTransaction{
			{
				ProviderTransactionID: "tx-1",
				AmountInCents:         -5230,
				CurrencyCode:          "BRL",
				Description:           "Foreign purchase",
				OccurredAt:            time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
				Settlement:            openfinance.SettlementSettled,
			},
			{
				ProviderTransactionID: "tx-2",
				AmountInCents:         4231,
				CurrencyCode:          "BRL",
				Description:           "Refund",
				OccurredAt:            time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
				Settlement:            openfinance.SettlementPending,
			},
		}, transactions)
	})

	t.Run("should return no transaction at all when one of them cannot be translated", func(t *testing.T) {
		t.Parallel()

		provider := creditCardProvider(t, map[string]string{"": unreadablePageJSON})

		transactions, err := provider.FetchTransactions(context.Background(), "card-1", time.Time{})

		require.ErrorContains(t, err, "tx-1")
		assert.Empty(t, transactions)
	})

	t.Run("should report the open bill of a card as a debt", func(t *testing.T) {
		t.Parallel()

		balance, err := creditCardProvider(t, nil).FetchBalance(context.Background(), "card-1")

		require.NoError(t, err)
		assert.Equal(t, int64(-50000), balance.AmountInCents)
		assert.Equal(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC), balance.AsOf)
	})
}
