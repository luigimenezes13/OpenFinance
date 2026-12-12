package main

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	agentsportfolio "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/portfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	agentsuser "github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/api"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	portfolioview "github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

type silent struct{}

func (silent) Consider(context.Context, agent.Fact) (agent.Proposal, bool, error) {
	return agent.Proposal{}, false, nil
}

func keysOf(roster agent.Roster) []string {
	keys := []string{}
	_ = roster.Each(func(a agent.Agent) error {
		keys = append(keys, a.Key().String())
		return nil
	})
	return keys
}

func TestRosterFor(t *testing.T) {
	organizing := agent.New(must(suggestion.NewAgentKey("benchmark-watcher")), suggestion.Organization, silent{}, "PositionRecorded")
	advising := agent.New(must(suggestion.NewAgentKey("allocation-reviewer")), suggestion.InvestmentAdvice, silent{}, "PositionRecorded")
	tests := []struct {
		name       string
		allocation string
		want       []string
	}{
		{"should run only the organization agents while the allocation suggestion is off", "off", []string{"benchmark-watcher"}},
		{"should run the advice agents too once the allocation suggestion is on", "on", []string{"benchmark-watcher", "allocation-reviewer"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, keysOf(rosterFor(tt.allocation, organizing, advising))); diff != "" {
				t.Errorf("roster mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should know every value that the configuration accepts", func(t *testing.T) {
		for value := range allocationFeatures {
			if _, known := agentAllowances[value]; !known {
				t.Errorf("agentAllowances[%s] is missing", value)
			}
		}
	})
}

func TestAdvicePolicyFor(t *testing.T) {
	tests := []struct {
		name       string
		allocation string
		want       suggestion.AdvicePolicy
	}{
		{"should keep advice disabled while the allocation suggestion is off", "off", suggestion.AdviceDisabled{}},
		{"should allow advice to the operator once the allocation suggestion is on", "on", suggestion.AdviceToOperator{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := advicePolicyFor(tt.allocation); got != tt.want {
				t.Errorf("advicePolicyFor(%s) = %T, want %T", tt.allocation, got, tt.want)
			}
		})
	}
}

var rulesOnly = agentReasoningConfig{name: "rules"}

const deliveryDeadline = 15 * time.Second

func await(t *testing.T, db *sql.DB, what string, query string, want int) {
	t.Helper()
	deadline := time.Now().Add(deliveryDeadline)
	for {
		var got int
		if err := db.QueryRowContext(t.Context(), query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: got %d after %v, want %d", what, got, deliveryDeadline, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func day(month time.Month, number int) shared.Date {
	return shared.DateOf(time.Date(2026, month, number, 0, 0, 0, 0, time.UTC))
}

// holdTrailingCDB records a CDB worth 1000.00 on november 1 and 1001.00 on
// december 1, a return of 0.10% while the mock CDI returned about 1.07%.
func holdTrailingCDB(t *testing.T, db *sql.DB, unitOfWork events.UnitOfWork, investor shared.InvestorID) {
	t.Helper()
	ctx := t.Context()
	opened := must(connection.Open(must(connection.NewID(uuid.New())), investor, "mock", uuid.NewString(), "Banco Mock", time.Now()))
	if err := persistence.NewConnections(db).Add(ctx, opened); err != nil {
		t.Fatal(err)
	}
	cdb := must(holding.Open(must(holding.NewID(uuid.New())), investor, opened.ID(), "cdb", "CDB", holding.FixedIncome, shared.BRL))
	for _, recorded := range []struct {
		asOf shared.Date
		net  int64
	}{{day(time.November, 1), 100000}, {day(time.December, 1), 100100}} {
		amount := shared.BRL.Cents(recorded.net)
		err := unitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
			if err := cdb.Record(must(holding.NewPositionSnapshot(recorded.asOf, amount, amount, shared.BRL.Cents(0)))); err != nil {
				return err
			}
			outbox.Record(cdb.RecordedEvents()...)
			return persistence.NewHoldings(db).SaveAll(ctx, holding.NewHoldings(cdb))
		})
		if err != nil {
			t.Fatalf("record %v: %v", recorded.asOf, err)
		}
	}
}

func TestAgentsThroughTheQueue(t *testing.T) {
	db := postgrestest.New(t)
	discard := slog.New(slog.DiscardHandler)
	wiring := must(newOutbox(db, discard, outbox.Config{MaxWorkers: 2, JobTimeout: 5 * time.Second, PollInterval: 20 * time.Millisecond, Logger: discard}))
	measurer := measureperformance.New(persistence.NewHistory(db), mockbank.CDI{}, time.Now)
	if _, err := newAgents(agentsDependencies{db: db, measurer: measurer, drift: newDriftMeasurer(db), wiring: wiring, allocation: "off", reasoning: rulesOnly, now: time.Now}); err != nil {
		t.Fatal(err)
	}
	investor := must(shared.NewInvestorID(uuid.New()))
	holdTrailingCDB(t, db, wiring.portfolio, investor)
	if err := wiring.queue.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := wiring.queue.Stop(5 * time.Second); err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	})
	const deliveries = `SELECT count(*) FROM river_job WHERE kind = 'event_delivery' AND args->>'subscriber' = 'agents'`
	const stored = `SELECT count(*) FROM agent_suggestions`

	t.Run("should store the suggestion the benchmark watcher makes about a recorded position", func(t *testing.T) {
		await(t, db, "deliveries to the agents completed", deliveries+` AND state = 'completed'`, 2)

		var recipient, agentKey, action, status, rationale, originName string
		err := db.QueryRowContext(t.Context(), `SELECT recipient_id, agent, action, status, rationale, origin_event_name FROM agent_suggestions`).
			Scan(&recipient, &agentKey, &action, &status, &rationale, &originName)
		if err != nil {
			t.Fatalf("read the suggestion: %v", err)
		}
		got := []string{recipient, agentKey, action, status, originName}
		want := []string{investor.String(), "benchmark-watcher", "review_performance_report", "suggested", "PositionRecorded"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("suggestion mismatch (-want +got):\n%s", diff)
		}
		if !strings.HasPrefix(rationale, "Nos últimos 30 dias a sua carteira rendeu 0,10% e o CDI rendeu ") {
			t.Errorf("rationale = %q", rationale)
		}
	})
	t.Run("should create no duplicate when the events are delivered again", func(t *testing.T) {
		if _, err := db.ExecContext(t.Context(), `UPDATE river_job SET state = 'available', finalized_at = NULL, scheduled_at = now()
			WHERE kind = 'event_delivery' AND args->>'subscriber' = 'agents'`); err != nil {
			t.Fatal(err)
		}

		await(t, db, "deliveries to the agents completed again", deliveries+` AND state = 'completed' AND attempt >= 2`, 2)

		await(t, db, "suggestions stored", stored, 1)
	})
}

// countedDrift counts how many times the agents ask the drift.
type countedDrift struct {
	measurer agentsportfolio.DriftMeasurer
	asked    atomic.Int64
}

func (c *countedDrift) Measure(ctx context.Context, investor shared.InvestorID) (portfolioview.AllocationDrift, error) {
	c.asked.Add(1)
	return c.measurer.Measure(ctx, investor)
}

var driftedHoldingNames = []string{"CDB Banco Mock 2028", "Fundo Alpha Multimercado"}

// holdDriftedModeratePortfolio assesses a moderate profile and records a CDB
// of 550.00 and a fund of 450.00: 45% in funds against a reference of 20%,
// and nothing in variable income against 20%.
func holdDriftedModeratePortfolio(t *testing.T, db *sql.DB, unitOfWork events.UnitOfWork, investor shared.InvestorID) {
	t.Helper()
	ctx := t.Context()
	answers := assessinvestorprofile.Answers{Objective: "growth", EmergencyReserve: "yes", Horizon: "under_2_years", Knowledge: "basic"}
	assessed, err := assessinvestorprofile.New(persistence.NewInvestorProfiles(db), unitOfWork, time.Now).Assess(ctx, investor, answers)
	if err != nil || assessed.RiskProfile != "moderate" {
		t.Fatalf("Assess() = %+v, %v, want a moderate profile", assessed, err)
	}
	opened := must(connection.Open(must(connection.NewID(uuid.New())), investor, "mock", uuid.NewString(), "Banco Mock", time.Now()))
	if err := persistence.NewConnections(db).Add(ctx, opened); err != nil {
		t.Fatal(err)
	}
	for _, held := range []struct {
		name string
		kind holding.Kind
		net  int64
	}{{driftedHoldingNames[0], holding.FixedIncome, 55000}, {driftedHoldingNames[1], holding.MutualFund, 45000}} {
		recordPosition(t, db, unitOfWork, must(holding.Open(must(holding.NewID(uuid.New())), investor, opened.ID(), uuid.NewString(), held.name, held.kind, shared.BRL)), held.net)
	}
}

func recordPosition(t *testing.T, db *sql.DB, unitOfWork events.UnitOfWork, held *holding.Holding, net int64) {
	t.Helper()
	amount := shared.BRL.Cents(net)
	err := unitOfWork.Run(t.Context(), func(ctx context.Context, outbox events.Outbox) error {
		if err := held.Record(must(holding.NewPositionSnapshot(day(time.December, 1), amount, amount, shared.BRL.Cents(0)))); err != nil {
			return err
		}
		outbox.Record(held.RecordedEvents()...)
		return persistence.NewHoldings(db).SaveAll(ctx, holding.NewHoldings(held))
	})
	if err != nil {
		t.Fatalf("record %v: %v", held.ID(), err)
	}
}

type allocationScenario struct {
	db          *sql.DB
	investor    shared.InvestorID
	drift       *countedDrift
	suggestions *api.Suggestions
}

func startDriftedScenario(t *testing.T, allocation string) allocationScenario {
	t.Helper()
	db := postgrestest.New(t)
	discard := slog.New(slog.DiscardHandler)
	wiring := must(newOutbox(db, discard, outbox.Config{MaxWorkers: 2, JobTimeout: 5 * time.Second, PollInterval: 20 * time.Millisecond, Logger: discard}))
	drift := &countedDrift{measurer: newDriftMeasurer(db)}
	measurer := measureperformance.New(persistence.NewHistory(db), mockbank.CDI{}, time.Now)
	suggestions, err := newAgents(agentsDependencies{db: db, measurer: measurer, drift: drift, wiring: wiring, allocation: allocation, reasoning: rulesOnly, now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	investor := must(shared.NewInvestorID(uuid.New()))
	holdDriftedModeratePortfolio(t, db, wiring.portfolio, investor)
	if err := wiring.queue.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := wiring.queue.Stop(5 * time.Second); err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	})
	return allocationScenario{db: db, investor: investor, drift: drift, suggestions: suggestions}
}

const (
	agentDeliveries  = `SELECT count(*) FROM river_job WHERE kind = 'event_delivery' AND args->>'subscriber' = 'agents'`
	everyDelivery    = `SELECT count(*) FROM river_job WHERE kind = 'event_delivery'`
	failedDeliveries = everyDelivery + ` AND state IN ('retryable', 'discarded')`
	adviceStored     = `SELECT count(*) FROM agent_suggestions WHERE nature = 'investment_advice'`
)

func TestAllocationReviewerThroughTheQueueWhileTheKeyIsOff(t *testing.T) {
	scenario := startDriftedScenario(t, "off")

	t.Run("should deliver only the recorded positions to the agents and suggest no advice", func(t *testing.T) {
		await(t, scenario.db, "deliveries of the recorded positions to the agents completed", agentDeliveries+` AND state = 'completed'`, 2)
		await(t, scenario.db, "deliveries to every subscriber completed", everyDelivery+` AND state <> 'completed'`, 0)

		await(t, scenario.db, "advice suggestions", adviceStored, 0)
		await(t, scenario.db, "deliveries retryable or discarded", failedDeliveries, 0)
		await(t, scenario.db, "deliveries of the assessed profile to the agents", agentDeliveries+` AND args->>'event_name' = 'InvestorProfileAssessed'`, 0)
		if asked := scenario.drift.asked.Load(); asked != 0 {
			t.Errorf("the drift was asked %d times, want never", asked)
		}
	})
}

func TestAllocationReviewerThroughTheQueueWhileTheKeyIsOn(t *testing.T) {
	scenario := startDriftedScenario(t, "on")
	const wantRationale = "A sua carteira tem 45% em fundos e a referência do seu perfil moderado é 20%. " +
		"A comparação da alocação mostra cada classe de ativo da sua carteira ao lado da referência do seu perfil."

	t.Run("should store one advice suggestion to review the allocation, in words of asset classes only", func(t *testing.T) {
		await(t, scenario.db, "deliveries of the positions and the profile to the agents completed", agentDeliveries+` AND state = 'completed'`, 3)
		await(t, scenario.db, "deliveries to every subscriber completed", everyDelivery+` AND state <> 'completed'`, 0)

		await(t, scenario.db, "advice suggestions", adviceStored, 1)
		await(t, scenario.db, "deliveries retryable or discarded", failedDeliveries, 0)
		var recipient, agentKey, action, status, rationale, points string
		err := scenario.db.QueryRowContext(t.Context(), `SELECT recipient_id, agent, action, status, rationale, checked_points::text FROM agent_suggestions WHERE nature = 'investment_advice'`).
			Scan(&recipient, &agentKey, &action, &status, &rationale, &points)
		if err != nil {
			t.Fatalf("read the suggestion: %v", err)
		}
		got := []string{recipient, agentKey, action, status, rationale}
		want := []string{scenario.investor.String(), "allocation-reviewer", "review_allocation", "suggested", wantRationale}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("suggestion mismatch (-want +got):\n%s", diff)
		}
		for _, forbidden := range append(slices.Clone(driftedHoldingNames), "compre", "venda", "comprar", "vender") {
			if strings.Contains(strings.ToLower(rationale+points), strings.ToLower(forbidden)) {
				t.Errorf("the suggestion mentions %q: %s %s", forbidden, rationale, points)
			}
		}
		if scenario.drift.asked.Load() == 0 {
			t.Error("the drift was never asked")
		}
	})
	t.Run("should create no duplicate when the events are delivered again", func(t *testing.T) {
		if _, err := scenario.db.ExecContext(t.Context(), `UPDATE river_job SET state = 'available', finalized_at = NULL, scheduled_at = now()
			WHERE kind = 'event_delivery' AND args->>'subscriber' = 'agents'`); err != nil {
			t.Fatal(err)
		}

		await(t, scenario.db, "deliveries to the agents completed again", agentDeliveries+` AND state = 'completed' AND attempt >= 2`, 3)

		await(t, scenario.db, "advice suggestions", adviceStored, 1)
		await(t, scenario.db, "deliveries retryable or discarded", failedDeliveries, 0)
	})
	t.Run("should let the recipient accept it like any suggestion, which executes nothing", func(t *testing.T) {
		var stored uuid.UUID
		if err := scenario.db.QueryRowContext(t.Context(), `SELECT id FROM agent_suggestions WHERE nature = 'investment_advice'`).Scan(&stored); err != nil {
			t.Fatal(err)
		}

		accepted, err := scenario.suggestions.Acceptor.Accept(t.Context(), must(suggestion.NewID(stored)), must(agentsuser.NewID(scenario.investor.UUID())))

		if err != nil || accepted.Status != "accepted" || accepted.Nature != "investment_advice" || accepted.Action != "review_allocation" {
			t.Fatalf("Accept() = %+v, %v, want the advice accepted", accepted, err)
		}
		await(t, scenario.db, "accepted advice suggestions", adviceStored+` AND status = 'accepted'`, 1)
	})
}
