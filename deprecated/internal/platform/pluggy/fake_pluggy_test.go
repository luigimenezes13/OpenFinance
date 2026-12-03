package pluggy_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

const (
	testClientID     = "test-client-id"
	testClientSecret = "test-client-secret"
)

const bankAccountJSON = `{
  "id": "acc-1",
  "type": "BANK",
  "subtype": "CHECKING_ACCOUNT",
  "number": "0001/12345-0",
  "name": "Checking account",
  "balance": 1234.56,
  "itemId": "item-1",
  "currencyCode": "BRL",
  "createdAt": "2026-11-01T10:00:00.000Z",
  "updatedAt": "2026-11-30T12:00:00.000Z"
}`

type recordedRequest struct {
	method string
	path   string
	query  string
	apiKey string
}

type fakePluggy struct {
	server    *httptest.Server
	mutex     sync.Mutex
	requests  []recordedRequest
	authCalls int
}

func newFakePluggy(t *testing.T, routes map[string]http.HandlerFunc) *fakePluggy {
	t.Helper()

	fake := &fakePluggy{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", fake.issueAPIKey)
	for pattern, handler := range routes {
		mux.HandleFunc(pattern, handler)
	}
	fake.server = httptest.NewServer(fake.record(mux))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakePluggy) client() *pluggy.Client {
	return pluggy.New(pluggy.Config{BaseURL: f.server.URL, ClientID: testClientID, ClientSecret: testClientSecret})
}

func (f *fakePluggy) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		f.mutex.Lock()
		f.requests = append(f.requests, recordedRequest{
			method: request.Method,
			path:   request.URL.Path,
			query:  request.URL.RawQuery,
			apiKey: request.Header.Get("X-API-KEY"),
		})
		f.mutex.Unlock()
		next.ServeHTTP(writer, request)
	})
}

func (f *fakePluggy) issueAPIKey(writer http.ResponseWriter, request *http.Request) {
	var credentials struct {
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if err := json.NewDecoder(request.Body).Decode(&credentials); err != nil || credentials.ClientID != testClientID || credentials.ClientSecret != testClientSecret {
		writer.WriteHeader(http.StatusUnauthorized)
		return
	}

	f.mutex.Lock()
	f.authCalls++
	issued := f.authCalls
	f.mutex.Unlock()

	respondJSON(writer, http.StatusOK, fmt.Sprintf(`{"apiKey":"key-%d"}`, issued))
}

func (f *fakePluggy) authCount() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.authCalls
}

func (f *fakePluggy) requestsTo(method string, path string) []recordedRequest {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	matching := make([]recordedRequest, 0, len(f.requests))
	for _, recorded := range f.requests {
		if recorded.method == method && recorded.path == path {
			matching = append(matching, recorded)
		}
	}
	return matching
}

func respondJSON(writer http.ResponseWriter, status int, body string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write([]byte(body))
}

func refusalJSON(codeDescription string) string {
	return fmt.Sprintf(`{"code":403,"codeDescription":%q,"message":"refused"}`, codeDescription)
}

func respondWith(status int, body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		respondJSON(writer, status, body)
	}
}
