//go:build devauth

package api

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/pluggy"
)

// pluggyAddr is where the fake Pluggy waits for deprecated.
const pluggyAddr = "127.0.0.1:18090"

// TestContractPluggy is TestContract for imports from Pluggy. It also proves
// that both versions send the same requests to Pluggy.
//
// To run it on deprecated, start its devauth binary with the provider pluggy
// and PLUGGY_BASE_URL=http://127.0.0.1:18090, and set CONTRACT_PLUGGY_URL. The
// binary must be new, because it keeps the key of Pluggy.
func TestContractPluggy(t *testing.T) {
	var requests pluggyLog
	fake := httptest.NewUnstartedServer(requests.record(fakePluggy()))
	if os.Getenv("CONTRACT_URL") != "" {
		l, err := net.Listen("tcp", pluggyAddr)
		if err != nil {
			t.Fatal(err)
		}
		fake.Listener.Close()
		fake.Listener = l
	}
	fake.Start()
	t.Cleanup(fake.Close)

	a := startAPI(t, "CONTRACT_PLUGGY_URL", pluggy.New(fake.URL, "id", "secret"))
	a.run(t, "pluggy", pluggySteps)
	compare(t, filepath.Join("testdata", "contract", "pluggy.requests.txt"), []string{requests.text()}, *update && a.deprecated)
}

// pluggyLog keeps the requests that arrive.
type pluggyLog struct {
	mu   sync.Mutex
	list []string
}

func (l *pluggyLog) record(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.list = append(l.list, strings.TrimSpace(r.Method+" "+r.URL.String()+" "+r.Header.Get("X-API-KEY")))
		l.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func (l *pluggyLog) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.list, "\n")
}

// fakePluggy has one account for each case. It refuses the first key.
func fakePluggy() http.Handler {
	keys := 0
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", func(w http.ResponseWriter, r *http.Request) {
		keys++
		fmt.Fprintf(w, `{"apiKey":"key-%d"}`, keys)
	})
	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") == "key-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch id := r.PathValue("id"); id {
		case "consent":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"code":403,"codeDescription":"BALANCE_CONSENT_ERROR","message":"refused"}`)
		case "blocked":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"code":403,"codeDescription":"CLIENT_IP_NOT_ALLOWED","message":"refused"}`)
		case "gone":
			w.WriteHeader(http.StatusNotFound)
		case "down":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "card":
			io.WriteString(w, `{"id":"card","type":"CREDIT","balance":500.00,"currencyCode":"BRL","updatedAt":"2026-10-31T12:00:00.000Z"}`)
		default:
			fmt.Fprintf(w, `{"id":%q,"type":"BANK","balance":1234.5,"currencyCode":"BRL","updatedAt":"2026-10-30T12:00:00.000Z"}`, id)
		}
	})
	mux.HandleFunc("GET /v2/transactions", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fmt.Fprint(w, pluggyPages[q.Get("accountId")+q.Get("after")])
	})
	return mux
}

func pluggyTx(id, amount, kind, status, date string) string {
	return fmt.Sprintf(`{"id":%q,"description":"Compra %s","currencyCode":"BRL","amount":%s,"date":%q,"type":%q,"status":%q,"providerId":null}`,
		id, id, amount, date, kind, status)
}

// pluggyPages has the pages by account and cursor.
var pluggyPages = map[string]string{
	"bank": `{"results":[` + pluggyTx("tx-1", "42.31", "DEBIT", "POSTED", "2026-10-20T00:00:00.000Z") + `,` +
		pluggyTx("tx-2", "-3500", "CREDIT", "POSTED", "2026-10-19T00:00:00.000Z") +
		`],"next":"?accountId=bank&after=-2"}`,
	"bank-2": `{"results":[{"id":"tx-3","description":"Foreign purchase","currencyCode":"USD","amount":10.00,"amountInAccountCurrency":52.3,` +
		`"date":"2026-10-18T00:00:00.000Z","type":"DEBIT","status":"POSTED"},` +
		pluggyTx("tx-4", "99.90", "DEBIT", "PENDING", "2999-01-01T00:00:00.000Z") + `],"next":null}`,
	"card":     `{"results":[],"next":null}`,
	"rounded":  `{"results":[` + pluggyTx("tx-1", "0.001", "DEBIT", "POSTED", "2026-10-20T00:00:00.000Z") + `],"next":null}`,
	"no id":    `{"results":[` + pluggyTx("", "1", "DEBIT", "POSTED", "2026-10-20T00:00:00.000Z") + `],"next":null}`,
	"future":   `{"results":[` + pluggyTx("tx-1", "1", "DEBIT", "POSTED", "2999-01-01T00:00:00.000Z") + `],"next":null}`,
	"no value": `{"results":[` + pluggyTx("tx-1", "0.00", "DEBIT", "POSTED", "2026-10-20T00:00:00.000Z") + `],"next":null}`,
}

var pluggySteps = append([]step{
	{name: "account", as: "ana.pluggy", request: "POST /v1/accounts", body: `{"name":"Conta","kind":"checking","currency":"BRL"}`, save: map[string]string{"account": "id"}},
}, importEach("consent", "blocked", "gone", "down", "rounded", "no id", "future", "no value", "bank", "card")...)

// importEach imports from each account of the fake Pluggy into the same one.
func importEach(ids ...string) []step {
	var steps []step
	for _, id := range ids {
		steps = append(steps,
			step{name: "connect", exec: `UPDATE accounts SET source_provider = 'pluggy', source_provider_account_id = '` + id + `', balance_as_of = '2000-01-01' WHERE id = '{account}'`},
			step{name: "import from " + id, as: "ana.pluggy", request: "POST /v1/transactions/import", body: `{"account_id":"{account}","since":"2026-10-01T22:00:00Z"}`},
			step{name: "balance after " + id, as: "ana.pluggy", request: "GET /v1/accounts/{account}"},
			step{name: "transactions after " + id, as: "ana.pluggy", request: "GET /v1/transactions"},
		)
	}
	return steps
}
