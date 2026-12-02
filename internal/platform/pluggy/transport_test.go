package pluggy_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func TestInterruptedResponse(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run("should report as unavailable a body cut in the middle of a "+http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			fake := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /accounts/acc-1": func(writer http.ResponseWriter, _ *http.Request) {
					writer.Header().Set("Content-Length", "1000")
					respondJSON(writer, status, `{"id":"acc-1",`)
				},
			})

			_, err := fake.client().GetAccount(context.Background(), "acc-1")

			require.ErrorIs(t, err, pluggy.ErrUnavailable)
		})
	}

	t.Run("should report as unavailable a body that stalls until the timeout", func(t *testing.T) {
		t.Parallel()

		fake := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1": func(writer http.ResponseWriter, request *http.Request) {
				respondJSON(writer, http.StatusOK, `{"id":"acc-1",`)
				_ = http.NewResponseController(writer).Flush()
				<-request.Context().Done()
			},
		})
		client := pluggy.New(pluggy.Config{
			BaseURL:      fake.server.URL,
			ClientID:     testClientID,
			ClientSecret: testClientSecret,
			Timeout:      500 * time.Millisecond,
		})

		_, err := client.GetAccount(context.Background(), "acc-1")

		require.ErrorIs(t, err, pluggy.ErrUnavailable)
		assert.Len(t, fake.requestsTo(http.MethodGet, "/accounts/acc-1"), 1, "the stall is in the account, not in the login")
	})
}
