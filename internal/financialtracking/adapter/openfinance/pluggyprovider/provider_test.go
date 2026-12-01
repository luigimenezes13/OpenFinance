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

func providerAnswering(t *testing.T, accountStatus int) *pluggyprovider.Provider {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"apiKey":"key-1"}`))
	})
	mux.HandleFunc("GET /accounts/acc-1", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(accountStatus)
		_, _ = writer.Write([]byte(`{"message":"error","code":0}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := pluggy.New(pluggy.Config{BaseURL: server.URL, ClientID: "test-client-id", ClientSecret: "test-client-secret"})
	return pluggyprovider.New(client)
}

func TestProvider(t *testing.T) {
	t.Parallel()

	t.Run("should be named pluggy, the provider an account Source carries", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "pluggy", providerAnswering(t, http.StatusOK).Name())
	})
}

func TestProviderErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		status  int
		wantErr error
	}{
		{name: "should report 429 as an unavailable provider", status: http.StatusTooManyRequests, wantErr: openfinance.ErrProviderUnavailable},
		{name: "should report 503 as an unavailable provider", status: http.StatusServiceUnavailable, wantErr: openfinance.ErrProviderUnavailable},
		{name: "should report 404 as an unavailable provider", status: http.StatusNotFound, wantErr: openfinance.ErrProviderUnavailable},
		{name: "should report a rejected consent as an expired consent", status: http.StatusForbidden, wantErr: openfinance.ErrConsentExpired},
	}

	for _, testCase := range cases {
		t.Run(testCase.name+" when fetching the balance", func(t *testing.T) {
			t.Parallel()

			_, err := providerAnswering(t, testCase.status).FetchBalance(context.Background(), "acc-1")

			require.ErrorIs(t, err, testCase.wantErr)
			assert.NotErrorIs(t, err, pluggy.ErrRateLimited, "no transport sentinel leaks past the port")
			assert.NotErrorIs(t, err, pluggy.ErrUnavailable, "no transport sentinel leaks past the port")
		})

		t.Run(testCase.name+" when fetching transactions", func(t *testing.T) {
			t.Parallel()

			_, err := providerAnswering(t, testCase.status).FetchTransactions(context.Background(), "acc-1", time.Time{})

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}
