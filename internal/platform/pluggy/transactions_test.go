package pluggy_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func transactionJSON(id string) string {
	return fmt.Sprintf(`{
  "id": %q,
  "description": "Card purchase",
  "descriptionRaw": null,
  "currencyCode": "BRL",
  "amount": 42.31,
  "date": "2026-11-20T00:00:00.000Z",
  "type": "DEBIT",
  "status": "POSTED",
  "providerId": null,
  "accountId": "acc-1",
  "createdAt": "2026-11-20T03:00:00.000Z",
  "updatedAt": "2026-11-20T03:00:00.000Z"
}`, id)
}

func pageJSON(transactionID string, next string) string {
	return fmt.Sprintf(`{"results":[%s],"next":%s}`, transactionJSON(transactionID), next)
}

func threePages(onSecondPage func()) http.HandlerFunc {
	pages := map[string]string{
		"":         pageJSON("tx-1", `"?accountId=acc-1&after=cursor-2"`),
		"cursor-2": pageJSON("tx-2", `"?accountId=acc-1&after=cursor-3"`),
		"cursor-3": pageJSON("tx-3", `null`),
	}
	return func(writer http.ResponseWriter, request *http.Request) {
		after := request.URL.Query().Get("after")
		if after == "cursor-2" {
			onSecondPage()
		}
		respondJSON(writer, http.StatusOK, pages[after])
	}
}

func idsOf(transactions []pluggy.Transaction) []string {
	ids := make([]string, 0, len(transactions))
	for _, transaction := range transactions {
		ids = append(ids, transaction.ID)
	}
	return ids
}

func TestListTransactions(t *testing.T) {
	t.Parallel()

	t.Run("should follow the cursor through three pages and return every transaction in order", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/transactions": threePages(func() {}),
		})

		transactions, err := fake.client().ListTransactions(context.Background(), "acc-1", time.Time{})

		require.NoError(t, err)
		assert.Equal(t, []string{"tx-1", "tx-2", "tx-3"}, idsOf(transactions))
		assert.Len(t, fake.requestsTo(http.MethodGet, "/v2/transactions"), 3, "one request per page")
	})

	t.Run("should send accountId and dateFrom and never dateTo, so a scheduled future payment is not cut off", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/transactions": respondWith(http.StatusOK, pageJSON("tx-1", `null`)),
		})

		_, err := fake.client().ListTransactions(context.Background(), "acc-1", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))

		require.NoError(t, err)
		requests := fake.requestsTo(http.MethodGet, "/v2/transactions")
		require.Len(t, requests, 1)
		query, err := url.ParseQuery(requests[0].query)
		require.NoError(t, err)
		assert.Equal(t, "acc-1", query.Get("accountId"))
		assert.Equal(t, "2026-11-01", query.Get("dateFrom"))
		assert.False(t, query.Has("dateTo"), "the URL must not carry dateTo")
	})

	t.Run("should omit dateFrom when asked for the whole history", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/transactions": respondWith(http.StatusOK, pageJSON("tx-1", `null`)),
		})

		_, err := fake.client().ListTransactions(context.Background(), "acc-1", time.Time{})

		require.NoError(t, err)
		requests := fake.requestsTo(http.MethodGet, "/v2/transactions")
		require.Len(t, requests, 1)
		query, err := url.ParseQuery(requests[0].query)
		require.NoError(t, err)
		assert.Equal(t, "acc-1", query.Get("accountId"))
		assert.False(t, query.Has("dateFrom"))
	})

	t.Run("should stop in the middle when the context is cancelled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/transactions": threePages(cancel),
		})

		transactions, err := fake.client().ListTransactions(ctx, "acc-1", time.Time{})

		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, transactions, "a cancelled listing returns no partial result")
		assert.Len(t, fake.requestsTo(http.MethodGet, "/v2/transactions"), 2, "the third page is never requested")
	})
}

func TestListTransactionsRepeatedCursor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		nextAfter    map[string]string
		wantRequests int
	}{
		{
			name:         "should stop with an error when the cursor does not advance",
			nextAfter:    map[string]string{"": "cursor-2", "cursor-2": "cursor-2"},
			wantRequests: 2,
		},
		{
			name:         "should stop with an error when the cursor goes back to an earlier page",
			nextAfter:    map[string]string{"": "cursor-2", "cursor-2": "cursor-3", "cursor-3": "cursor-2"},
			wantRequests: 3,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			fake := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /v2/transactions": func(writer http.ResponseWriter, request *http.Request) {
					next := testCase.nextAfter[request.URL.Query().Get("after")]
					respondJSON(writer, http.StatusOK, pageJSON("tx-1", fmt.Sprintf("%q", "?accountId=acc-1&after="+next)))
				},
			})

			transactions, err := fake.client().ListTransactions(ctx, "acc-1", time.Time{})

			require.ErrorContains(t, err, "repeated cursor")
			assert.Empty(t, transactions, "an endless listing returns no partial result")
			assert.Len(t, fake.requestsTo(http.MethodGet, "/v2/transactions"), testCase.wantRequests)
		})
	}
}
