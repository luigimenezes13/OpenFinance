package pluggy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"
)

const accountJSON = `{"id":"acc-1","type":"BANK","balance":1234.56,"currencyCode":"BRL","updatedAt":"2026-11-30T12:00:00.000Z"}`

// fakePluggy gives key-1, key-2 and so on, and keeps the requests as
// "GET /path?query key".
type fakePluggy struct {
	*httptest.Server
	mu   sync.Mutex
	got  []string
	keys int
}

func newFakePluggy(t *testing.T, routes map[string]http.HandlerFunc) *fakePluggy {
	t.Helper()
	f := &fakePluggy{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", f.auth)
	for pattern, h := range routes {
		mux.HandleFunc(pattern, h)
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.got = append(f.got, strings.TrimSpace(r.Method+" "+r.URL.String()+" "+r.Header.Get("X-API-KEY")))
		f.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakePluggy) auth(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !cmp.Equal(in, map[string]string{"clientId": "id", "clientSecret": "secret"}) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	f.keys++
	n := f.keys
	f.mu.Unlock()
	fmt.Fprintf(w, `{"apiKey":"key-%d"}`, n)
}

func (f *fakePluggy) client() *Client { return New(f.URL+"/", "id", "secret") }

func (f *fakePluggy) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

// onlyKey answers with the account for one key, and refuses the others with h.
func onlyKey(key string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != key {
			h(w, r)
			return
		}
		io.WriteString(w, accountJSON)
	}
}

func refusal(code string) string {
	return fmt.Sprintf(`{"code":403,"codeDescription":%q,"message":"refused"}`, code)
}

func TestAccount(t *testing.T) {
	f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/{id}": answer(200, accountJSON)})

	got, err := f.client().account(t.Context(), "acc/1")
	if err != nil {
		t.Fatalf("account(acc/1) error = %v, want nil", err)
	}

	want := account{ID: "acc-1", Type: "BANK", Balance: "1234.56", Currency: "BRL", UpdatedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("account(acc/1) (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"POST /auth", "GET /accounts/acc%2F1 key-1"}, f.requests()); diff != "" {
		t.Errorf("requests (-want +got):\n%s", diff)
	}
}

func TestRequestErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"forbidden", 403, `{"message":"error"}`, `pluggy: forbidden: code ""`},
		{"IP address not allowed", 403, refusal("CLIENT_IP_NOT_ALLOWED"), `pluggy: forbidden: code "CLIENT_IP_NOT_ALLOWED"`},
		{"forbidden without JSON", 403, `<html>blocked</html>`, "pluggy: forbidden: unreadable body"},
		{"consent", 403, refusal("BALANCE_CONSENT_ERROR"), "pluggy: consent rejected"},
		{"not found", 404, "", "pluggy: not found"},
		{"rate limited", 429, "", "pluggy: rate limited"},
		{"internal error", 500, "", "pluggy: unavailable: status 500"},
		{"unavailable", 503, "", "pluggy: unavailable: status 503"},
		{"bad request", 400, "", "pluggy: unexpected status 400"},
		{"not JSON", 200, "<html>", "pluggy: decode response: invalid character '<' looking for beginning of value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": answer(tt.status, tt.body)})
			_, err := f.client().account(t.Context(), "acc-1")
			if err == nil || err.Error() != tt.want {
				t.Errorf("account(acc-1) error = %v, want %s", err, tt.want)
			}
			if got := f.requests(); len(got) != 2 {
				t.Errorf("requests = %q, want one login and one account", got)
			}
		})
	}
}

func TestUnavailable(t *testing.T) {
	stalled := func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":`)
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}
	cut := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			w.WriteHeader(status)
			io.WriteString(w, `{"id":`)
		}
	}
	tests := []struct {
		name string
		h    http.HandlerFunc
	}{
		{"body cut in a 200", cut(200)},
		{"body cut in a 403", cut(403)},
		{"body that stalls", stalled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": tt.h})
			c := f.client()
			if _, err := c.currentKey(t.Context()); err != nil {
				t.Fatalf("login error = %v, want nil", err)
			}
			c.http.Timeout = 200 * time.Millisecond
			if _, err := c.account(t.Context(), "acc-1"); !errors.Is(err, errUnavailable) {
				t.Errorf("account(acc-1) error = %v, want %v", err, errUnavailable)
			}
		})
	}

	t.Run("no server", func(t *testing.T) {
		f := newFakePluggy(t, nil)
		f.Close()
		if _, err := f.client().account(t.Context(), "acc-1"); !errors.Is(err, errUnavailable) {
			t.Errorf("account(acc-1) error = %v, want %v", err, errUnavailable)
		}
	})
}

func TestRedirectIsNotFollowed(t *testing.T) {
	other := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": answer(200, accountJSON)})
	redirect := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}
	login := httptest.NewServer(http.HandlerFunc(redirect))
	defer login.Close()
	f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": redirect})

	for name, c := range map[string]*Client{"login": New(login.URL, "id", "secret"), "account": f.client()} {
		if _, err := c.account(t.Context(), "acc-1"); err == nil || !strings.Contains(err.Error(), "unexpected status 307") {
			t.Errorf("%s: account(acc-1) error = %v, want unexpected status 307", name, err)
		}
	}
	if got := other.requests(); len(got) != 0 {
		t.Errorf("the other host got %q, want nothing", got)
	}
}

func TestRefusedKey(t *testing.T) {
	tests := []struct {
		name     string
		accepted string
		refuse   http.HandlerFunc
		wantErr  error
	}{
		{"accepted", "key-1", answer(401, ""), nil},
		{"401 and then accepted", "key-2", answer(401, ""), nil},
		{"403 and then accepted", "key-2", answer(403, refusal("API_KEY_MISSING_OR_INVALID")), nil},
		{"401 twice", "key-3", answer(401, ""), errUnauthorized},
		{"403 twice", "key-3", answer(403, refusal("API_KEY_MISSING_OR_INVALID")), errUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": onlyKey(tt.accepted, tt.refuse)})
			if _, err := f.client().account(t.Context(), "acc-1"); !errors.Is(err, tt.wantErr) {
				t.Errorf("account(acc-1) error = %v, want %v", err, tt.wantErr)
			}
			want := []string{"POST /auth", "GET /accounts/acc-1 key-1"}
			if tt.accepted != "key-1" {
				want = append(want, "POST /auth", "GET /accounts/acc-1 key-2")
			}
			if diff := cmp.Diff(want, f.requests()); diff != "" {
				t.Errorf("requests (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRefusedLoginIsNotRepeated(t *testing.T) {
	f := newFakePluggy(t, nil)
	_, err := New(f.URL, "id", "wrong").account(t.Context(), "acc-1")
	if !errors.Is(err, errUnauthorized) {
		t.Errorf("account(acc-1) error = %v, want %v", err, errUnauthorized)
	}
	if diff := cmp.Diff([]string{"POST /auth"}, f.requests()); diff != "" {
		t.Errorf("requests (-want +got):\n%s", diff)
	}
}

func TestConcurrentRequestsShareTheKey(t *testing.T) {
	f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": onlyKey("key-1", answer(401, ""))})
	c := f.client()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := c.account(t.Context(), "acc-1"); err != nil {
				t.Errorf("account(acc-1) error = %v, want nil", err)
			}
		})
	}
	wg.Wait()
	if f.keys != 1 {
		t.Errorf("logins = %d, want 1", f.keys)
	}
}

// Two requests leave with key-1, and the second refusal arrives after the first
// request already replaced the key.
func TestLateRefusalKeepsTheNewKey(t *testing.T) {
	var refusals atomic.Int32
	var sent sync.WaitGroup
	sent.Add(2)
	firstDone := make(chan struct{})
	f := newFakePluggy(t, map[string]http.HandlerFunc{
		"GET /accounts/acc-1": onlyKey("key-2", func(w http.ResponseWriter, _ *http.Request) {
			late := refusals.Add(1) == 2
			sent.Done()
			sent.Wait()
			if late {
				<-firstDone
			}
			w.WriteHeader(http.StatusUnauthorized)
		}),
	})
	c := f.client()
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := c.account(t.Context(), "acc-1")
			errs <- err
		}()
	}
	first := <-errs
	close(firstDone)
	if err := errors.Join(first, <-errs); err != nil {
		t.Errorf("account(acc-1) error = %v, want nil", err)
	}
	if f.keys != 2 {
		t.Errorf("logins = %d, want 2", f.keys)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKeyLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("https://pluggy.test", "id", "secret")
		logins := 0
		c.http.Transport = roundTripper(func(*http.Request) (*http.Response, error) {
			logins++
			if logins == 1 {
				return nil, errors.New("no network")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"apiKey":"key-%d"}`, logins)))}, nil
		})

		steps := []struct {
			wait time.Duration
			want string
		}{
			{0, ""}, // the failed login is not kept
			{0, "key-2"},
			{110*time.Minute - time.Second, "key-2"},
			{time.Second, "key-3"},
		}
		for _, s := range steps {
			time.Sleep(s.wait)
			if got, err := c.currentKey(context.Background()); got != s.want || (err != nil) != (s.want == "") {
				t.Errorf("currentKey() after %v = %q, %v, want %q", s.wait, got, err, s.want)
			}
		}
	})
}
