package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventmapper"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessperformancefee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/connectinstitution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/consolidateportfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listconnections"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listfeeassessments"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureallocationdrift"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/readinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/synchronizeconnection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

// emailVerifier takes the token as the e-mail of the user.
func emailVerifier(_ context.Context, token string) (user.Identity, error) {
	return user.Identity{Subject: "test:" + token, Email: token, EmailVerified: true}, nil
}

func newPortfolio(db *sql.DB, cdi benchmark.Benchmark, allocation func(*sql.DB) AllocationFeature) *Portfolio {
	connections := persistence.NewConnections(db)
	holdings := persistence.NewHoldings(db)
	unitOfWork := outboxUnitOfWork(db)
	provider := mockbank.Investments{}
	return &Portfolio{
		Connector: connectinstitution.New(connections, provider, unitOfWork, time.Now, uuid.New),
		Lister:    listconnections.New(connections),
		Synchronizer: synchronizeconnection.New(synchronizeconnection.Dependencies{
			Connections: connections, Holdings: holdings, Provider: provider, UnitOfWork: unitOfWork, Now: time.Now, NewID: uuid.New,
		}),
		Consolidator: consolidateportfolio.New(connections, holdings),
		Measurer:     measureperformance.New(persistence.NewHistory(db), cdi, time.Now),
		FeeAssessor: assessperformancefee.New(assessperformancefee.Dependencies{
			History:     persistence.NewHistory(db),
			Benchmark:   cdi,
			Assessments: persistence.NewFeeAssessments(db),
			Schedule:    fee.DefaultSchedule(),
			Policy:      fee.ChargingDisabled{},
			UnitOfWork:  unitOfWork,
			Now:         feeClock,
			NewID:       uuid.New,
		}),
		FeeLister:  listfeeassessments.New(persistence.NewFeeAssessments(db), fee.ChargingDisabled{}),
		Allocation: allocation(db),
	}
}

// outboxUnitOfWork stores the events in the outbox of db, with the log as its
// only subscriber, and starts no worker.
func outboxUnitOfWork(db *sql.DB) *persistence.UnitOfWork {
	mappers := must(outbox.NewMappers(eventmapper.All()...))
	subscriptions := must(outbox.NewSubscriptions(outbox.NewDomainEventLog(slog.New(slog.DiscardHandler), mappers.EventNames()...)))
	queue := must(outbox.NewQueue(db, subscriptions, outbox.DefaultConfig(slog.New(slog.DiscardHandler))))
	return persistence.NewUnitOfWork(db, queue.Writer(mappers))
}

func allocationOff(*sql.DB) AllocationFeature { return AllocationOff{} }

func allocationOn(db *sql.DB) AllocationFeature {
	profiles := persistence.NewInvestorProfiles(db)
	return AllocationOn{
		Assessor: assessinvestorprofile.New(profiles, outboxUnitOfWork(db), feeClock),
		Reader:   readinvestorprofile.New(profiles),
		Measurer: measureallocationdrift.New(measureallocationdrift.Dependencies{
			Profiles: profiles, Connections: persistence.NewConnections(db), Holdings: persistence.NewHoldings(db), Now: feeClock,
		}),
	}
}

// feeClock is december 11 2026, so the semesters closed are always the same.
func feeClock() time.Time { return time.Date(2026, time.December, 11, 12, 0, 0, 0, time.UTC) }

type portfolioClient struct {
	t   *testing.T
	url string
	db  *sql.DB
}

func startPortfolio(t *testing.T) portfolioClient {
	t.Helper()
	return startPortfolioWith(t, mockbank.CDI{})
}

func startPortfolioWith(t *testing.T, cdi benchmark.Benchmark) portfolioClient {
	t.Helper()
	return startPortfolioWithAllocation(t, cdi, allocationOff)
}

func startPortfolioWithAllocation(t *testing.T, cdi benchmark.Benchmark, allocation func(*sql.DB) AllocationFeature) portfolioClient {
	t.Helper()
	db := postgrestest.New(t)
	s := NewServer(ledger.NewStore(db), user.NewStore(db, emailVerifier), mockbank.Bank{}, newPortfolio(db, cdi, allocation), db.PingContext, slog.New(slog.DiscardHandler))
	srv := httptest.NewServer(s.Handler(nil))
	t.Cleanup(srv.Close)
	return portfolioClient{t, srv.URL, db}
}

// send returns the status and the body decoded into a map or a list.
func (c portfolioClient) send(as, method, path, body string) (int, any) {
	c.t.Helper()
	request, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+as+"@example.com")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatalf("read answer: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		c.t.Fatalf("%s %s answered %d %q, not JSON", method, path, response.StatusCode, raw)
	}
	return response.StatusCode, decoded
}

func (c portfolioClient) connect(as, item string) string {
	c.t.Helper()
	status, body := c.send(as, "POST", "/v1/portfolio/connections", `{"item_id":"`+item+`"}`)
	if status != http.StatusCreated {
		c.t.Fatalf("connect %s = %d %v, want 201", item, status, body)
	}
	return field(body, "id").(string)
}

func (c portfolioClient) count(table string) int {
	c.t.Helper()
	var n int
	if err := c.db.QueryRowContext(c.t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		c.t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func field(body any, name string) any {
	return body.(map[string]any)[name]
}

func errorCode(body any) any {
	return field(field(body, "error"), "code")
}

func TestPortfolioConnections(t *testing.T) {
	c := startPortfolio(t)
	id := c.connect("ana", "item-ana")

	t.Run("should answer the new connection", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/portfolio/connections", "")
		connections := field(body, "connections").([]any)
		if status != http.StatusOK || len(connections) != 1 {
			t.Fatalf("GET connections = %d %v, want one connection", status, body)
		}
		got := connections[0].(map[string]any)
		delete(got, "connected_at")
		want := map[string]any{"id": id, "provider": "mock", "item_id": "item-ana", "institution_name": "Banco Mock", "last_synchronized_at": nil}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("connection mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should list nothing for another investor", func(t *testing.T) {
		status, body := c.send("bia", "GET", "/v1/portfolio/connections", "")
		if status != http.StatusOK || len(field(body, "connections").([]any)) != 0 {
			t.Errorf("GET connections as bia = %d %v, want an empty list", status, body)
		}
	})

	tests := []struct {
		name       string
		as         string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"should refuse a body without item_id", "ana", "POST", "/v1/portfolio/connections", `{}`, 400, "bad_request"},
		{"should refuse a body that is not JSON", "ana", "POST", "/v1/portfolio/connections", `item`, 400, "bad_request"},
		{"should refuse an item that is already connected", "bia", "POST", "/v1/portfolio/connections", `{"item_id":"item-ana"}`, 409, "connection_already_exists"},
		{"should refuse to synchronize the connection of another investor", "bia", "POST", "/v1/portfolio/connections/" + id + "/synchronizations", "", 403, "forbidden"},
		{"should refuse to synchronize a connection that does not exist", "ana", "POST", "/v1/portfolio/connections/" + uuid.NewString() + "/synchronizations", "", 404, "connection_not_found"},
		{"should refuse an id that is not a uuid", "ana", "POST", "/v1/portfolio/connections/abc/synchronizations", "", 400, "bad_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := c.send(tt.as, tt.method, tt.path, tt.body)
			if status != tt.wantStatus || errorCode(body) != tt.wantCode {
				t.Errorf("%s %s = %d %v, want %d %s", tt.method, tt.path, status, body, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestPortfolioSynchronization(t *testing.T) {
	c := startPortfolio(t)
	id := c.connect("ana", "item-ana")

	for _, round := range []string{"first", "second"} {
		status, body := c.send("ana", "POST", "/v1/portfolio/connections/"+id+"/synchronizations", "")
		if status != http.StatusOK || field(body, "holdings") != json.Number("3") || field(field(body, "connection"), "last_synchronized_at") == nil {
			t.Fatalf("%s synchronization = %d %v, want 3 holdings and a synchronization time", round, status, body)
		}
	}

	t.Run("should keep one snapshot per holding per day and each movement once", func(t *testing.T) {
		got := []int{c.count("portfolio_holdings"), c.count("portfolio_position_snapshots"), c.count("portfolio_movements")}
		if diff := cmp.Diff([]int{3, 3, 3}, got); diff != "" {
			t.Errorf("rows of holdings, snapshots, movements mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should consolidate the portfolio", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/portfolio/holdings", "")
		if status != http.StatusOK {
			t.Fatalf("GET holdings = %d %v, want 200", status, body)
		}
		holdings := field(body, "holdings").([]any)
		first := holdings[0].(map[string]any)
		today := time.Now().UTC().Format(time.DateOnly)
		wantFirst := map[string]any{
			"id": first["id"], "connection_id": id, "institution_name": "Banco Mock", "name": "CDB Banco Mock 110% CDI",
			"kind": "fixed_income", "currency": "BRL", "as_of": today, "gross": json.Number("105000"), "net": json.Number("104210"), "taxes": json.Number("790"),
		}
		if diff := cmp.Diff(wantFirst, first); diff != "" {
			t.Errorf("first holding mismatch (-want +got):\n%s", diff)
		}
		wantTotals := map[string]any{
			"by_institution": []any{map[string]any{"institution_name": "Banco Mock", "currency": "BRL", "net": json.Number("187065")}},
			"by_kind": []any{
				map[string]any{"kind": "etf", "currency": "BRL", "net": json.Number("31475")},
				map[string]any{"kind": "fixed_income", "currency": "BRL", "net": json.Number("104210")},
				map[string]any{"kind": "mutual_fund", "currency": "BRL", "net": json.Number("51380")},
			},
			"by_currency": []any{map[string]any{"currency": "BRL", "net": json.Number("187065")}},
		}
		if diff := cmp.Diff(wantTotals, field(body, "totals")); diff != "" {
			t.Errorf("totals mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should show nothing of it to another investor", func(t *testing.T) {
		status, body := c.send("bia", "GET", "/v1/portfolio/holdings", "")
		if status != http.StatusOK || len(field(body, "holdings").([]any)) != 0 {
			t.Errorf("GET holdings as bia = %d %v, want no holdings", status, body)
		}
	})
}
