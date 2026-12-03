package pluggy_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func TestGetAccount(t *testing.T) {
	t.Parallel()

	t.Run("should request the account by id and keep the balance as the literal decimal, never a float", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": respondWith(http.StatusOK, bankAccountJSON),
		})

		account, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.NoError(t, err)
		assert.Equal(t, "acc-1", account.ID)
		assert.Equal(t, "BANK", account.Type)
		assert.Equal(t, json.Number("1234.56"), account.Balance)
		assert.Equal(t, "BRL", account.CurrencyCode)
		assert.Equal(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC), account.UpdatedAt.UTC())
		assert.Len(t, fake.requestsTo(http.MethodGet, "/accounts/acc-1"), 1)
	})
}

func TestErrorClassification(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		status  int
		wantErr error
	}{
		{name: "should classify a 403 without a known code as forbidden", status: http.StatusForbidden, wantErr: pluggy.ErrForbidden},
		{name: "should classify 404 as not found", status: http.StatusNotFound, wantErr: pluggy.ErrNotFound},
		{name: "should classify 429 as rate limited", status: http.StatusTooManyRequests, wantErr: pluggy.ErrRateLimited},
		{name: "should classify 500 as unavailable", status: http.StatusInternalServerError, wantErr: pluggy.ErrUnavailable},
		{name: "should classify 503 as unavailable", status: http.StatusServiceUnavailable, wantErr: pluggy.ErrUnavailable},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fake := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /accounts/acc-1": respondWith(testCase.status, `{"message":"error","code":0}`),
			})

			_, err := fake.client().GetAccount(context.Background(), "acc-1")

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}

	t.Run("should not disguise an unexpected 400 as a transient failure", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": respondWith(http.StatusBadRequest, `{"message":"bad request","code":400}`),
		})

		_, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.Error(t, err)
		assert.NotErrorIs(t, err, pluggy.ErrUnavailable)
	})

	t.Run("should classify a network failure as unavailable", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, nil)
		client := fake.client()
		fake.server.Close()

		_, err := client.GetAccount(context.Background(), "acc-1")

		require.ErrorIs(t, err, pluggy.ErrUnavailable)
	})

	t.Run("should report a body that is not JSON as a decode error", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": respondWith(http.StatusOK, `<html>gateway</html>`),
		})

		_, err := fake.client().GetAccount(context.Background(), "acc-1")

		require.ErrorContains(t, err, "decode")
	})
}

func TestForbiddenClassification(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "should classify a consent code as a rejected consent", body: refusalJSON("BALANCE_CONSENT_ERROR"), wantErr: pluggy.ErrConsentRejected},
		{name: "should not blame the consent when the IP address is not allowed", body: refusalJSON("CLIENT_IP_NOT_ALLOWED"), wantErr: pluggy.ErrForbidden},
		{name: "should not blame the consent when the permissions are insufficient", body: refusalJSON("FORBIDDEN_INSUFFICIENT_PERMISSIONS"), wantErr: pluggy.ErrForbidden},
		{name: "should not blame the consent when the body is not JSON", body: `<html>blocked</html>`, wantErr: pluggy.ErrForbidden},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fake := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /accounts/acc-1": respondWith(http.StatusForbidden, testCase.body),
			})

			_, err := fake.client().GetAccount(context.Background(), "acc-1")

			require.ErrorIs(t, err, testCase.wantErr)
			assert.Equal(t, 1, fake.authCount(), "the apiKey was not the problem, so it is not renewed")
		})
	}
}
