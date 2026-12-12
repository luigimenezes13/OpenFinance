package main

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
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
	if _, err := newAgents(agentsDependencies{db: db, measurer: measurer, drift: newDriftMeasurer(db), wiring: wiring, allocation: "off", now: time.Now}); err != nil {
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
