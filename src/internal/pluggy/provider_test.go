package pluggy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

var _ ledger.Provider = (*Client)(nil)

// pages serves the transactions of acc-1. The key is the cursor, and the first
// page has none.
func pages(m map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, m[r.URL.Query().Get("after")])
	}
}

func page(id, next string) string {
	body := fmt.Sprintf(`{"results":[{"id":%q,"description":"Card purchase","descriptionRaw":null,"currencyCode":"BRL","amount":42.31,`+
		`"amountInAccountCurrency":null,"date":"2026-11-20T00:00:00.000Z","type":"DEBIT","status":"POSTED"}]`, id)
	if next == "" {
		return body + `,"next":null}`
	}
	return body + fmt.Sprintf(`,"next":"?accountId=acc-1&after=%s"}`, next)
}

func TestTransactions(t *testing.T) {
	f := newFakePluggy(t, map[string]http.HandlerFunc{
		"GET /accounts/acc-1":  answer(200, accountJSON),
		"GET /v2/transactions": pages(map[string]string{"": page("tx-1", "c2"), "c2": page("tx-2", "c3"), "c3": page("tx-3", "")}),
	})

	got, err := f.client().Transactions(t.Context(), "acc-1", time.Date(2026, 11, 1, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Transactions(acc-1) error = %v, want nil", err)
	}

	var want []ledger.ProviderTransaction
	for _, id := range []string{"tx-1", "tx-2", "tx-3"} {
		want = append(want, ledger.ProviderTransaction{
			ID: id, Amount: -4231, Currency: "BRL", OccurredAt: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Description: "Card purchase",
		})
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Transactions(acc-1) (-want +got):\n%s", diff)
	}
	wantRequests := []string{
		"POST /auth",
		"GET /accounts/acc-1 key-1",
		"GET /v2/transactions?accountId=acc-1&dateFrom=2026-11-01 key-1",
		"GET /v2/transactions?accountId=acc-1&after=c2 key-1",
		"GET /v2/transactions?accountId=acc-1&after=c3 key-1",
	}
	if diff := cmp.Diff(wantRequests, f.requests()); diff != "" {
		t.Errorf("requests (-want +got):\n%s", diff)
	}
}

func TestTransactionsOfAllTime(t *testing.T) {
	f := newFakePluggy(t, map[string]http.HandlerFunc{
		"GET /accounts/acc-1":  answer(200, accountJSON),
		"GET /v2/transactions": answer(200, `{"results":[],"next":null}`),
	})
	got, err := f.client().Transactions(t.Context(), "acc-1", time.Time{})
	if err != nil || len(got) != 0 {
		t.Fatalf("Transactions(acc-1) = %v, %v, want none, nil", got, err)
	}
	if got, want := f.requests()[2], "GET /v2/transactions?accountId=acc-1 key-1"; got != want {
		t.Errorf("request = %q, want %q", got, want)
	}
}

func TestTransactionsStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tests := []struct {
		name    string
		ctx     context.Context
		h       http.HandlerFunc
		wantErr string
		want    int // pages requested
	}{
		{"cursor that does not advance", t.Context(), pages(map[string]string{"": page("1", "c2"), "c2": page("2", "c2")}), "repeated cursor", 2},
		{"cursor that goes back", t.Context(), pages(map[string]string{"": page("1", "c2"), "c2": page("2", "c3"), "c3": page("3", "c2")}), "repeated cursor", 3},
		{"transaction without a readable amount", t.Context(), answer(200, strings.Replace(page("tx-1", ""), "42.31", "0.001", 1)), "transaction tx-1", 1},
		{"canceled", ctx, func(w http.ResponseWriter, r *http.Request) {
			cancel()
			io.WriteString(w, page("1", "c2"))
		}, "context canceled", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /accounts/acc-1":  answer(200, accountJSON),
				"GET /v2/transactions": tt.h,
			})
			got, err := f.client().Transactions(tt.ctx, "acc-1", time.Time{})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || got != nil {
				t.Errorf("Transactions(acc-1) = %v, %v, want none and %q", got, err, tt.wantErr)
			}
			if n := len(f.requests()) - 2; n != tt.want {
				t.Errorf("pages requested = %d, want %d", n, tt.want)
			}
		})
	}
}

func TestProviderErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
		text   string
	}{
		{"consent", 403, refusal("BALANCE_CONSENT_ERROR"), ledger.ErrConsentExpired, "openfinance: consent expired, reconnect required: pluggy: consent rejected"},
		{"key", 403, refusal("API_KEY_MISSING_OR_INVALID"), ledger.ErrProviderUnavailable, "openfinance: provider unavailable: pluggy: unauthorized"},
		{"IP address", 403, refusal("CLIENT_IP_NOT_ALLOWED"), ledger.ErrProviderUnavailable, `openfinance: provider unavailable: pluggy: forbidden: code "CLIENT_IP_NOT_ALLOWED"`},
		{"not found", 404, "", ledger.ErrProviderUnavailable, "openfinance: provider unavailable: pluggy: not found"},
		{"rate limited", 429, "", ledger.ErrProviderUnavailable, "openfinance: provider unavailable: pluggy: rate limited"},
		{"down", 503, "", ledger.ErrProviderUnavailable, "openfinance: provider unavailable: pluggy: unavailable: status 503"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": answer(tt.status, tt.body)})
			c := f.client()
			_, balanceErr := c.Balance(t.Context(), "acc-1")
			_, txsErr := c.Transactions(t.Context(), "acc-1", time.Time{})
			for method, err := range map[string]error{"Balance": balanceErr, "Transactions": txsErr} {
				if !errors.Is(err, tt.want) || err.Error() != tt.text {
					t.Errorf("%s(acc-1) error = %v, want %s", method, err, tt.text)
				}
			}
		})
	}

	t.Run("transactions page", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /accounts/acc-1":  answer(200, accountJSON),
			"GET /v2/transactions": answer(503, ""),
		})
		if _, err := f.client().Transactions(t.Context(), "acc-1", time.Time{}); !errors.Is(err, ledger.ErrProviderUnavailable) {
			t.Errorf("Transactions(acc-1) error = %v, want %v", err, ledger.ErrProviderUnavailable)
		}
	})
}

func TestTranslateTransaction(t *testing.T) {
	inBRL := json.Number("52.3")
	tests := []struct {
		name string
		edit func(*transaction)
		want func(*ledger.ProviderTransaction) // nil for an error
	}{
		{"debit", func(tx *transaction) {}, func(p *ledger.ProviderTransaction) {}},
		{"credit", func(tx *transaction) { tx.Type = "CREDIT" }, func(p *ledger.ProviderTransaction) { p.Amount = 1000 }},
		{"negative debit", func(tx *transaction) { tx.Amount = "-10.00" }, func(p *ledger.ProviderTransaction) {}},
		{"negative credit", func(tx *transaction) { tx.Amount, tx.Type = "-10.00", "CREDIT" }, func(p *ledger.ProviderTransaction) { p.Amount = 1000 }},
		{"pending in the future", func(tx *transaction) {
			tx.Status, tx.Date = "PENDING", time.Date(2999, 1, 1, 0, 0, 0, 0, time.FixedZone("", -3*60*60))
		}, func(p *ledger.ProviderTransaction) {
			p.Pending, p.OccurredAt = true, time.Date(2999, 1, 1, 3, 0, 0, 0, time.UTC)
		}},
		{"purchase in another currency", func(tx *transaction) {
			tx.Currency, tx.AmountInAccountCurrency = "USD", &inBRL
		}, func(p *ledger.ProviderTransaction) { p.Amount = -5230 }},
		{"another currency without the converted amount", func(tx *transaction) { tx.Currency = "USD" }, func(p *ledger.ProviderTransaction) { p.Currency = "USD" }},
		{"unknown status", func(tx *transaction) { tx.Status = "REVERSED" }, nil},
		{"unknown type", func(tx *transaction) { tx.Type = "TRANSFER" }, nil},
		{"third decimal place", func(tx *transaction) { tx.Amount = "10.001" }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
			in := transaction{ID: "tx-1", Description: "Card purchase", Currency: "BRL", Amount: "10.00", Date: date, Type: "DEBIT", Status: "POSTED"}
			tt.edit(&in)
			got, err := in.translate("BRL")
			if tt.want == nil {
				if err == nil {
					t.Errorf("translate() = %+v, nil, want an error", got)
				}
				return
			}
			want := ledger.ProviderTransaction{ID: "tx-1", Amount: -1000, Currency: "BRL", OccurredAt: date, Description: "Card purchase"}
			tt.want(&want)
			if diff := cmp.Diff(want, got); diff != "" || err != nil {
				t.Errorf("translate() error = %v (-want +got):\n%s", err, diff)
			}
		})
	}
}

func TestBalance(t *testing.T) {
	asOf := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name, old, new string
		want           ledger.ProviderBalance // zero for an error
	}{
		{"bank", "", "", ledger.ProviderBalance{Amount: 123456, Currency: "BRL", AsOf: asOf}},
		{"negative bank balance", "1234.56", "-0.5", ledger.ProviderBalance{Amount: -50, Currency: "BRL", AsOf: asOf}},
		{"open bill of a card", `"BANK"`, `"CREDIT"`, ledger.ProviderBalance{Amount: -123456, Currency: "BRL", AsOf: asOf}},
		{"investment", `"BANK"`, `"INVESTMENT"`, ledger.ProviderBalance{}},
		{"no date", `,"updatedAt":"2026-11-30T12:00:00.000Z"`, "", ledger.ProviderBalance{}},
		{"no balance", `"balance":1234.56,`, "", ledger.ProviderBalance{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.Replace(accountJSON, tt.old, tt.new, 1)
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /accounts/acc-1": answer(200, body)})
			got, err := f.client().Balance(t.Context(), "acc-1")
			if got != tt.want || (err != nil) != (tt.want == ledger.ProviderBalance{}) {
				t.Errorf("Balance(acc-1) of %s = %+v, %v, want %+v", body, got, err, tt.want)
			}
		})
	}
}
