//go:build devauth

package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

// TestContractDatabase proves that src can take over the database of
// deprecated, and give it back. Both versions write to one database in turns,
// and after each turn they must read the same from it.
func TestContractDatabase(t *testing.T) {
	if os.Getenv("CONTRACT_URL") == "" {
		t.Skip("needs the deprecated API in CONTRACT_URL")
	}
	old := startAPI(t, "CONTRACT_URL", nil)
	srv := httptest.NewServer(newServer(t, old.db, mockbank.Bank{}).Handler(nil))
	t.Cleanup(srv.Close)
	oldPlayer := &player{url: old.url, db: old.db, saved: map[string]string{}, seen: map[string]string{}}
	srcPlayer := &player{url: srv.URL, db: old.db, saved: oldPlayer.saved, seen: oldPlayer.seen}

	turns := []struct {
		name  string
		write func()
	}{
		{"deprecated fills the database", func() { oldPlayer.mustPlay(t, fillDatabase) }},
		{"migrate", func() {
			if _, err := postgres.Migrate(t.Context(), old.db); err != nil {
				t.Fatalf("postgres.Migrate() error = %v, want nil", err)
			}
		}},
		{"src changes the data", func() { srcPlayer.mustPlay(t, changeDatabase) }},
		{"deprecated changes it again", func() { oldPlayer.mustPlay(t, changeDatabase) }},
		{"src fills more", func() { srcPlayer.mustPlay(t, fillDatabase) }},
	}
	reads := []string{
		"/v1/me", "/v1/accounts", "/v1/accounts/{account}", "/v1/categories", "/v1/transactions",
		"/v1/transactions/{transaction}", "/v1/transactions?account_id={account}&category_id={category}&limit=2",
	}
	for _, turn := range turns {
		turn.write()
		for _, path := range reads {
			path = oldPlayer.fill(path)
			want, got := readAs(t, old.url+path), readAs(t, srv.URL+path)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("after %q, GET %s (-deprecated +src):\n%s", turn.name, path, diff)
			}
		}
	}
}

const databaseUser = "ana.database"

var fillDatabase = []step{
	{name: "account", as: databaseUser, request: "POST /v1/accounts", body: `{"name":"Conta","kind":"checking","currency":"BRL"}`, save: map[string]string{"account": "id"}},
	{name: "connect", exec: `UPDATE accounts SET source_provider = 'mock', source_provider_account_id = id::text, balance_as_of = '2000-01-01' WHERE id = '{account}'`},
	{name: "category", as: databaseUser, request: "POST /v1/categories", body: `{"name":"Casa"}`, save: map[string]string{"category": "id"}},
	{name: "child", as: databaseUser, request: "POST /v1/categories", body: `{"name":"Luz","parent_id":"{category}"}`, save: map[string]string{"child": "id"}},
	{name: "rule", as: databaseUser, request: "POST /v1/categories/{category}/rules", body: `{"keyword":"ALUGUEL"}`, save: map[string]string{"rule": "rules.0.id"}},
	{name: "transaction", as: databaseUser, request: "POST /v1/transactions", body: `{"account_id":"{account}","amount":-100,"occurred_at":"2026-08-01T10:00:00.123456-03:00","description":"Aluguel"}`, save: map[string]string{"transaction": "id"}},
	{name: "categorize", as: databaseUser, request: "PUT /v1/transactions/{transaction}/category", body: `{"category_id":"{category}"}`},
	{name: "import", as: databaseUser, request: "POST /v1/transactions/import", body: `{"account_id":"{account}"}`},
}

var changeDatabase = []step{
	{name: "rename the account", as: databaseUser, request: "PATCH /v1/accounts/{account}", body: `{"name":"Nova"}`},
	{name: "rename the category", as: databaseUser, request: "PATCH /v1/categories/{category}", body: `{"name":"Lar"}`},
	{name: "rename the child", as: databaseUser, request: "PATCH /v1/categories/{child}", body: `{"name":"Energia"}`},
	{name: "move the child", as: databaseUser, request: "PUT /v1/categories/{child}/parent", body: `{"parent_id":"{category}"}`},
	{name: "remove the rule", as: databaseUser, request: "DELETE /v1/categories/{category}/rules/{rule}"},
	{name: "rule", as: databaseUser, request: "POST /v1/categories/{category}/rules", body: `{"keyword":"LUZ"}`, save: map[string]string{"rule": "rules.0.id"}},
	{name: "transaction", as: databaseUser, request: "POST /v1/transactions", body: `{"account_id":"{account}","amount":200,"occurred_at":"2026-08-02T10:00:00Z","description":"Reembolso"}`, save: map[string]string{"transaction": "id"}},
	{name: "categorize", as: databaseUser, request: "PUT /v1/transactions/{transaction}/category", body: `{"category_id":"{child}","assigned_by":"rule"}`},
	{name: "import", as: databaseUser, request: "POST /v1/transactions/import", body: `{"account_id":"{account}"}`},
}

// mustPlay sends the steps, and fails when the API refuses one.
func (p *player) mustPlay(t *testing.T, steps []step) {
	t.Helper()
	for _, s := range steps {
		blocks, _ := p.play(t, []step{s})
		for _, b := range blocks {
			if !successPattern.MatchString(b) {
				t.Fatalf("the API at %s refused a step:\n%s", p.url, b)
			}
		}
	}
}

func readAs(t *testing.T, url string) string {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+databaseUser+"@example.com")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d %s, %v, want 200", url, res.StatusCode, body, err)
	}
	return string(body)
}
