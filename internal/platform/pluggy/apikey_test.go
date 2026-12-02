package pluggy_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func acceptingOnly(apiKey string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-API-KEY") != apiKey {
			respondJSON(writer, http.StatusUnauthorized, `{"message":"invalid apiKey","code":401}`)
			return
		}
		respondJSON(writer, http.StatusOK, bankAccountJSON)
	}
}

func TestAPIKeyCache(t *testing.T) {
	t.Parallel()

	t.Run("should authenticate once and reuse the apiKey across consecutive requests", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": acceptingOnly("key-1"),
		})
		client := fake.client()

		_, firstErr := client.GetAccount(context.Background(), "acc-1")
		_, secondErr := client.GetAccount(context.Background(), "acc-1")

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, 1, fake.authCount(), "one POST /auth for both requests")
		for _, recorded := range fake.requestsTo(http.MethodGet, "/accounts/acc-1") {
			assert.Equal(t, "key-1", recorded.apiKey)
		}
	})

	t.Run("should authenticate once when concurrent requests start together", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": acceptingOnly("key-1"),
		})
		client := fake.client()
		const concurrentRequests = 10
		errs := make([]error, concurrentRequests)
		var group sync.WaitGroup

		for index := range concurrentRequests {
			group.Go(func() {
				_, errs[index] = client.GetAccount(context.Background(), "acc-1")
			})
		}
		group.Wait()

		for _, err := range errs {
			require.NoError(t, err)
		}
		assert.Equal(t, 1, fake.authCount(), "the mutex lets a single request renew the key")
	})

	t.Run("should renew the apiKey once and repeat the request after a 401", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": acceptingOnly("key-2"),
		})

		account, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.NoError(t, err)
		assert.Equal(t, "acc-1", account.ID)
		assert.Equal(t, 2, fake.authCount(), "the first key is refused and renewed once")
		requests := fake.requestsTo(http.MethodGet, "/accounts/acc-1")
		require.Len(t, requests, 2, "the request is repeated once")
		assert.Equal(t, "key-1", requests[0].apiKey)
		assert.Equal(t, "key-2", requests[1].apiKey)
	})

	t.Run("should return ErrUnauthorized when the renewed apiKey is refused too", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": acceptingOnly("never-issued"),
		})

		_, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.ErrorIs(t, err, pluggy.ErrUnauthorized)
		assert.Equal(t, 2, fake.authCount(), "the key is renewed once, never in a loop")
		assert.Len(t, fake.requestsTo(http.MethodGet, "/accounts/acc-1"), 2)
	})
}

func TestAPIKeyRefusedWithForbidden(t *testing.T) {
	t.Parallel()

	forbiddingAllBut := func(apiKey string) http.HandlerFunc {
		return func(writer http.ResponseWriter, request *http.Request) {
			if request.Header.Get("X-API-KEY") != apiKey {
				respondJSON(writer, http.StatusForbidden, refusalJSON("API_KEY_MISSING_OR_INVALID"))
				return
			}
			respondJSON(writer, http.StatusOK, bankAccountJSON)
		}
	}

	t.Run("should renew the apiKey once and repeat the request after a 403 about the key", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": forbiddingAllBut("key-2"),
		})

		account, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.NoError(t, err)
		assert.Equal(t, "acc-1", account.ID)
		assert.Equal(t, 2, fake.authCount())
		assert.Len(t, fake.requestsTo(http.MethodGet, "/accounts/acc-1"), 2)
	})

	t.Run("should return ErrUnauthorized when the renewed apiKey gets a 403 too", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": forbiddingAllBut("never-issued"),
		})

		_, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.ErrorIs(t, err, pluggy.ErrUnauthorized)
		assert.Equal(t, 2, fake.authCount())
		assert.Len(t, fake.requestsTo(http.MethodGet, "/accounts/acc-1"), 2)
	})
}
