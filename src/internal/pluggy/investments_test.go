package pluggy

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var _ institution.Provider = Investments{}

var reportedOptions = cmp.AllowUnexported(holding.Kind{}, holding.MovementKind{}, shared.Currency{}, shared.Money{}, institution.ReportedStatus{})

const (
	itemJSON = `{"id":"item-1","status":"UPDATED","connector":{"id":601,"name":"Pluggy Bank","institutionUrl":"https://pluggy.ai"}}`

	investmentJSON = `{"id":"inv-1","itemId":"item-1","type":"MUTUAL_FUND","subtype":"MULTIMARKET_FUND","name":"Bahia AM Advisory FIC de FIM",` +
		`"code":"12.345.678/0001-00","isin":"BRBAHIA00001","balance":1359.39,"amount":1500,"taxes":40.61,"taxes2":100,` +
		`"currencyCode":"BRL","date":"2026-11-30T18:27:41.802Z","status":"ACTIVE","value":500,"quantity":3}`

	investmentTransactionJSON = `{"id":"itx-1","type":"BUY","movementType":"CREDIT","amount":1000,"netAmount":995.1,` +
		`"date":"2026-11-02T00:00:00.000Z","value":500,"quantity":2,"description":null}`
)

func (f *fakePluggy) investments() Investments { return NewInvestments(f.client()) }

func listing(results ...string) string {
	return `{"results":[` + strings.Join(results, ",") + `],"next":null}`
}

// investmentPage is a page of investments of item-1, with a cursor to next
// unless next is empty.
func investmentPage(id, next string) string {
	body := `{"results":[` + strings.Replace(investmentJSON, `"inv-1"`, fmt.Sprintf("%q", id), 1) + `]`
	if next == "" {
		return body + `,"next":null}`
	}
	return body + fmt.Sprintf(`,"next":"?itemId=item-1&after=%s"}`, next)
}

func transactionPage(id, next string) string {
	body := `{"results":[` + strings.Replace(investmentTransactionJSON, `"itx-1"`, fmt.Sprintf("%q", id), 1) + `]`
	if next == "" {
		return body + `,"next":null}`
	}
	return body + fmt.Sprintf(`,"next":"?dateFrom=2026-11-01&after=%s"}`, next)
}

func inBRL(cents int64) shared.Money {
	money, _ := shared.NewMoney(cents, shared.BRL)
	return money
}

func inUSD(cents int64) shared.Money {
	money, _ := shared.NewMoney(cents, shared.USD)
	return money
}

func fundReported() institution.ReportedHolding {
	return institution.ReportedHolding{
		Reference: "inv-1",
		Name:      "Bahia AM Advisory FIC de FIM",
		Kind:      holding.MutualFund,
		Currency:  shared.BRL,
		Status:    institution.StillHeld,
		AsOf:      time.Date(2026, 11, 30, 18, 27, 41, 802000000, time.UTC),
		Gross:     inBRL(150000),
		Net:       inBRL(135939),
		Taxes:     inBRL(14061),
	}
}

func TestInvestmentsName(t *testing.T) {
	t.Run("should be the name of the bank accounts provider", func(t *testing.T) {
		if got, want := (Investments{}).Name(), (&Client{}).Name(); got != want {
			t.Errorf("Name() = %q, want %q", got, want)
		}
	})
}

func TestInstitution(t *testing.T) {
	t.Run("should name the institution after the connector of the item", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /items/{id}": answer(200, itemJSON)})

		got, err := f.investments().Institution(t.Context(), "item/1")

		if err != nil || got != (institution.ReportedInstitution{Name: "Pluggy Bank"}) {
			t.Errorf("Institution(item/1) = %+v, %v, want Pluggy Bank, nil", got, err)
		}
		if diff := cmp.Diff([]string{"POST /auth", "GET /items/item%2F1 key-1"}, f.requests()); diff != "" {
			t.Errorf("requests (-want +got):\n%s", diff)
		}
	})
}

func TestHoldings(t *testing.T) {
	t.Run("should read every page of the item", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/investments": pages(map[string]string{"": investmentPage("inv-1", "c2"), "c2": investmentPage("inv-2", "c3"), "c3": investmentPage("inv-3", "")}),
		})

		got, err := f.investments().Holdings(t.Context(), "item-1")
		if err != nil {
			t.Fatalf("Holdings(item-1) error = %v, want nil", err)
		}

		var want []institution.ReportedHolding
		for _, id := range []string{"inv-1", "inv-2", "inv-3"} {
			reported := fundReported()
			reported.Reference = id
			want = append(want, reported)
		}
		if diff := cmp.Diff(want, got, reportedOptions); diff != "" {
			t.Errorf("Holdings(item-1) (-want +got):\n%s", diff)
		}
		wantRequests := []string{
			"POST /auth",
			"GET /v2/investments?itemId=item-1 key-1",
			"GET /v2/investments?itemId=item-1&after=c2 key-1",
			"GET /v2/investments?itemId=item-1&after=c3 key-1",
		}
		if diff := cmp.Diff(wantRequests, f.requests()); diff != "" {
			t.Errorf("requests (-want +got):\n%s", diff)
		}
	})

	t.Run("should stop at a cursor that goes back", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /v2/investments": pages(map[string]string{"": investmentPage("inv-1", "c2"), "c2": investmentPage("inv-2", "c2")}),
		})

		got, err := f.investments().Holdings(t.Context(), "item-1")

		if !errors.Is(err, errRepeatedCursor) || got != nil {
			t.Errorf("Holdings(item-1) = %v, %v, want none and %v", got, err, errRepeatedCursor)
		}
		if n := len(f.requests()) - 1; n != 2 {
			t.Errorf("pages requested = %d, want 2", n)
		}
	})
}

func TestReportHolding(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     func(*institution.ReportedHolding)
	}{
		{"should read a structured note", `"MUTUAL_FUND"`, `"COE"`, func(r *institution.ReportedHolding) { r.Kind = holding.StructuredNote }},
		{"should read an equity", `"MUTUAL_FUND"`, `"EQUITY"`, func(r *institution.ReportedHolding) { r.Kind = holding.Equity }},
		{"should read an ETF", `"MUTUAL_FUND"`, `"ETF"`, func(r *institution.ReportedHolding) { r.Kind = holding.ETF }},
		{"should read a fixed income", `"MUTUAL_FUND"`, `"FIXED_INCOME"`, func(r *institution.ReportedHolding) { r.Kind = holding.FixedIncome }},
		{"should read a mutual fund", "", "", func(r *institution.ReportedHolding) {}},
		{"should read a security as a pension", `"MUTUAL_FUND"`, `"SECURITY"`, func(r *institution.ReportedHolding) { r.Kind = holding.Pension }},
		{"should read any other asset", `"MUTUAL_FUND"`, `"OTHER"`, func(r *institution.ReportedHolding) { r.Kind = holding.OtherKind }},
		{"should take the net as the gross without an amount", `"amount":1500`, `"amount":null`, func(r *institution.ReportedHolding) { r.Gross = inBRL(135939) }},
		{"should count no income tax when it is null", `"taxes":40.61`, `"taxes":null`, func(r *institution.ReportedHolding) { r.Taxes = inBRL(10000) }},
		{"should count no financial tax when it is null", `"taxes2":100`, `"taxes2":null`, func(r *institution.ReportedHolding) { r.Taxes = inBRL(4061) }},
		{"should count no taxes when both are missing", `"taxes":40.61,"taxes2":100,`, "", func(r *institution.ReportedHolding) { r.Taxes = inBRL(0) }},
		{"should report a total withdrawal", `"ACTIVE"`, `"TOTAL_WITHDRAWAL"`, func(r *institution.ReportedHolding) { r.Status = institution.WithdrawnInFull }},
		{"should hold a pending subscription", `"ACTIVE"`, `"PENDING"`, func(r *institution.ReportedHolding) {}},
		{"should hold an investment without a status", `"status":"ACTIVE"`, `"status":null`, func(r *institution.ReportedHolding) {}},
		{"should read the currency", `"BRL"`, `"USD"`, func(r *institution.ReportedHolding) {
			r.Currency, r.Gross, r.Net, r.Taxes = shared.USD, inUSD(150000), inUSD(135939), inUSD(14061)
		}},
		{"should round a value with more places half to even", `"balance":1359.39`, `"balance":1359.385`, func(r *institution.ReportedHolding) { r.Net = inBRL(135938) }},
		{"should fall back to the code without a name", `"name":"Bahia AM Advisory FIC de FIM"`, `"name":"  "`, func(r *institution.ReportedHolding) { r.Name = "12.345.678/0001-00" }},
		{"should fall back to the ISIN without a name or code", `"name":"Bahia AM Advisory FIC de FIM","code":"12.345.678/0001-00"`, `"name":"","code":null`, func(r *institution.ReportedHolding) { r.Name = "BRBAHIA00001" }},
		{"should fall back to the id without a name, code or ISIN", `"name":"Bahia AM Advisory FIC de FIM","code":"12.345.678/0001-00","isin":"BRBAHIA00001"`, `"name":"","code":null,"isin":null`, func(r *institution.ReportedHolding) { r.Name = "inv-1" }},
		{"should refuse an unknown type", `"MUTUAL_FUND"`, `"CRYPTO"`, nil},
		{"should refuse an unknown status", `"ACTIVE"`, `"FROZEN"`, nil},
		{"should refuse an unknown currency", `"BRL"`, `"EUR"`, nil},
		{"should refuse an investment without a date", `"date":"2026-11-30T18:27:41.802Z",`, "", nil},
		{"should refuse an unreadable balance", `"balance":1359.39`, `"balance":1.5e3`, nil},
		{"should refuse an unreadable tax", `"taxes":40.61`, `"taxes":4e1`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := listing(strings.Replace(investmentJSON, tt.old, tt.new, 1))
			f := newFakePluggy(t, map[string]http.HandlerFunc{"GET /v2/investments": answer(200, body)})

			got, err := f.investments().Holdings(t.Context(), "item-1")

			if tt.want == nil {
				if err == nil || !strings.Contains(err.Error(), "investment inv-1") {
					t.Errorf("Holdings(item-1) of %s = %+v, %v, want an error about inv-1", body, got, err)
				}
				return
			}
			want := fundReported()
			tt.want(&want)
			if diff := cmp.Diff([]institution.ReportedHolding{want}, got, reportedOptions); diff != "" || err != nil {
				t.Errorf("Holdings(item-1) of %s error = %v (-want +got):\n%s", body, err, diff)
			}
		})
	}
}

func TestMovements(t *testing.T) {
	t.Run("should read every page since the day asked", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /investments/inv-1": answer(200, investmentJSON),
			"GET /v2/investments/inv-1/transactions": pages(map[string]string{
				"": transactionPage("itx-1", "c2"), "c2": transactionPage("itx-2", ""),
			}),
		})

		got, err := f.investments().Movements(t.Context(), "inv-1", time.Date(2026, 11, 1, 23, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("Movements(inv-1) error = %v, want nil", err)
		}

		var want []institution.ReportedMovement
		for _, id := range []string{"itx-1", "itx-2"} {
			want = append(want, institution.ReportedMovement{
				Reference: id, Kind: holding.Contribution, Amount: inBRL(100000), OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
			})
		}
		if diff := cmp.Diff(want, got, reportedOptions); diff != "" {
			t.Errorf("Movements(inv-1) (-want +got):\n%s", diff)
		}
		wantRequests := []string{
			"POST /auth",
			"GET /investments/inv-1 key-1",
			"GET /v2/investments/inv-1/transactions?dateFrom=2026-11-01 key-1",
			"GET /v2/investments/inv-1/transactions?dateFrom=2026-11-01&after=c2 key-1",
		}
		if diff := cmp.Diff(wantRequests, f.requests()); diff != "" {
			t.Errorf("requests (-want +got):\n%s", diff)
		}
	})

	t.Run("should read every movement without a day", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /investments/inv-1":                 answer(200, investmentJSON),
			"GET /v2/investments/inv-1/transactions": answer(200, listing()),
		})

		got, err := f.investments().Movements(t.Context(), "inv-1", time.Time{})

		if err != nil || len(got) != 0 {
			t.Fatalf("Movements(inv-1) = %v, %v, want none, nil", got, err)
		}
		if got, want := f.requests()[2], "GET /v2/investments/inv-1/transactions key-1"; got != want {
			t.Errorf("request = %q, want %q", got, want)
		}
	})

	t.Run("should stop at a cursor that does not advance", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /investments/inv-1":                 answer(200, investmentJSON),
			"GET /v2/investments/inv-1/transactions": pages(map[string]string{"": transactionPage("itx-1", "c2"), "c2": transactionPage("itx-2", "c2")}),
		})

		got, err := f.investments().Movements(t.Context(), "inv-1", time.Time{})

		if !errors.Is(err, errRepeatedCursor) || got != nil {
			t.Errorf("Movements(inv-1) = %v, %v, want none and %v", got, err, errRepeatedCursor)
		}
	})

	t.Run("should refuse an investment in an unknown currency", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /investments/inv-1": answer(200, strings.Replace(investmentJSON, `"BRL"`, `"EUR"`, 1)),
		})

		got, err := f.investments().Movements(t.Context(), "inv-1", time.Time{})

		if !errors.Is(err, shared.ErrCurrency) || got != nil {
			t.Errorf("Movements(inv-1) = %v, %v, want none and %v", got, err, shared.ErrCurrency)
		}
	})
}

func TestReportMovement(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		currency string
		want     func(*institution.ReportedMovement)
	}{
		{"should read a buy as a contribution of the gross amount", "", "", "BRL", func(m *institution.ReportedMovement) {}},
		{"should read a sale as a withdrawal of the net amount", `"BUY","movementType":"CREDIT"`, `"SELL","movementType":"DEBIT"`, "BRL", func(m *institution.ReportedMovement) {
			m.Kind, m.Amount = holding.Withdrawal, inBRL(99510)
		}},
		{"should read a sale without a net amount as a withdrawal of the gross amount", `"BUY","movementType":"CREDIT","amount":1000,"netAmount":995.1`, `"SELL","movementType":"DEBIT","amount":1000,"netAmount":null`, "BRL", func(m *institution.ReportedMovement) {
			m.Kind = holding.Withdrawal
		}},
		{"should read a tax by its gross amount", `"BUY","movementType":"CREDIT"`, `"TAX","movementType":"DEBIT"`, "BRL", func(m *institution.ReportedMovement) { m.Kind = holding.Tax }},
		{"should read interest as income of the net amount", `"BUY","movementType":"CREDIT"`, `"INTEREST","movementType":"DEBIT"`, "BRL", func(m *institution.ReportedMovement) {
			m.Kind, m.Amount = holding.Income, inBRL(99510)
		}},
		{"should read an amortization as income of the net amount", `"BUY","movementType":"CREDIT"`, `"AMORTIZATION","movementType":"DEBIT"`, "BRL", func(m *institution.ReportedMovement) {
			m.Kind, m.Amount = holding.Income, inBRL(99510)
		}},
		{"should read a transfer that came into the position", `"BUY"`, `"TRANSFER"`, "BRL", func(m *institution.ReportedMovement) { m.Kind = holding.TransferIn }},
		{"should read a transfer that left the position", `"BUY","movementType":"CREDIT"`, `"TRANSFER","movementType":"DEBIT"`, "BRL", func(m *institution.ReportedMovement) { m.Kind = holding.TransferOut }},
		{"should read a transfer without a direction as one that left, like Pluggy", `"BUY","movementType":"CREDIT"`, `"TRANSFER","movementType":null`, "BRL", func(m *institution.ReportedMovement) { m.Kind = holding.TransferOut }},
		{"should keep the amount positive", `"amount":1000`, `"amount":-1000`, "BRL", func(m *institution.ReportedMovement) {}},
		{"should round an amount with more places half to even", `"amount":1000`, `"amount":1000.125`, "BRL", func(m *institution.ReportedMovement) { m.Amount = inBRL(100012) }},
		{"should take the currency of the investment", "", "", "USD", func(m *institution.ReportedMovement) { m.Amount = inUSD(100000) }},
		{"should skip interest credited to the position, which is no flow", `"BUY"`, `"INTEREST"`, "BRL", nil},
		{"should skip an amortization credited to the position", `"BUY"`, `"AMORTIZATION"`, "BRL", nil},
		{"should skip a transfer without an amount", `"BUY","movementType":"CREDIT","amount":1000`, `"TRANSFER","movementType":"CREDIT","amount":null`, "BRL", nil},
		{"should skip a transfer of zero", `"BUY","movementType":"CREDIT","amount":1000`, `"TRANSFER","movementType":"DEBIT","amount":0`, "BRL", nil},
		{"should skip an amount that rounds to zero", `"amount":1000`, `"amount":0.004`, "BRL", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := listing(strings.Replace(investmentTransactionJSON, tt.old, tt.new, 1))
			f := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /investments/inv-1":                 answer(200, strings.Replace(investmentJSON, `"BRL"`, fmt.Sprintf("%q", tt.currency), 1)),
				"GET /v2/investments/inv-1/transactions": answer(200, body),
			})

			got, err := f.investments().Movements(t.Context(), "inv-1", time.Time{})

			var want []institution.ReportedMovement
			if tt.want != nil {
				movement := institution.ReportedMovement{
					Reference: "itx-1", Kind: holding.Contribution, Amount: inBRL(100000), OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
				}
				tt.want(&movement)
				want = append(want, movement)
			}
			if diff := cmp.Diff(want, got, reportedOptions); diff != "" || err != nil {
				t.Errorf("Movements(inv-1) of %s error = %v (-want +got):\n%s", body, err, diff)
			}
		})
	}
}

func TestReportMovementRefuses(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
	}{
		{"should refuse an unknown type", `"BUY"`, `"SPLIT"`},
		{"should refuse a transfer in an unknown direction", `"BUY","movementType":"CREDIT"`, `"TRANSFER","movementType":"SIDEWAYS"`},
		{"should refuse an unreadable amount", `"amount":1000`, `"amount":1e3`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := listing(strings.Replace(investmentTransactionJSON, tt.old, tt.new, 1))
			f := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /investments/inv-1":                 answer(200, investmentJSON),
				"GET /v2/investments/inv-1/transactions": answer(200, body),
			})

			got, err := f.investments().Movements(t.Context(), "inv-1", time.Time{})

			if err == nil || !strings.Contains(err.Error(), "investment transaction itx-1") || got != nil {
				t.Errorf("Movements(inv-1) of %s = %v, %v, want none and an error about itx-1", body, got, err)
			}
		})
	}
}

func TestInvestmentErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"should ask to connect again when the consent was rejected", 403, refusal("BALANCE_CONSENT_ERROR"), institution.ErrConsentExpired},
		{"should report an item that Pluggy does not know", 404, `{"code":404,"message":"Item not found"}`, institution.ErrItemNotFound},
		{"should report a refused key as unavailable", 403, refusal("API_KEY_MISSING_OR_INVALID"), institution.ErrProviderUnavailable},
		{"should report a blocked address as unavailable", 403, refusal("CLIENT_IP_NOT_ALLOWED"), institution.ErrProviderUnavailable},
		{"should report a rate limit as unavailable", 429, "", institution.ErrProviderUnavailable},
		{"should report Pluggy down as unavailable", 503, "", institution.ErrProviderUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refuse := answer(tt.status, tt.body)
			f := newFakePluggy(t, map[string]http.HandlerFunc{
				"GET /items/item-1":                      refuse,
				"GET /v2/investments":                    refuse,
				"GET /investments/inv-1":                 refuse,
				"GET /v2/investments/inv-1/transactions": refuse,
			})
			investments := f.investments()

			_, institutionErr := investments.Institution(t.Context(), "item-1")
			_, holdingsErr := investments.Holdings(t.Context(), "item-1")
			_, movementsErr := investments.Movements(t.Context(), "inv-1", time.Time{})

			for method, err := range map[string]error{"Institution": institutionErr, "Holdings": holdingsErr, "Movements": movementsErr} {
				if !errors.Is(err, tt.want) {
					t.Errorf("%s error = %v, want %v", method, err, tt.want)
				}
			}
		})
	}

	t.Run("should report a failed page of movements", func(t *testing.T) {
		f := newFakePluggy(t, map[string]http.HandlerFunc{
			"GET /investments/inv-1":                 answer(200, investmentJSON),
			"GET /v2/investments/inv-1/transactions": answer(503, ""),
		})

		if _, err := f.investments().Movements(t.Context(), "inv-1", time.Time{}); !errors.Is(err, institution.ErrProviderUnavailable) {
			t.Errorf("Movements(inv-1) error = %v, want %v", err, institution.ErrProviderUnavailable)
		}
	})
}
