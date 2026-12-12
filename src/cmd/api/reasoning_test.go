package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/openrouter"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	agentsuser "github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

// fakeOpenRouter answers every chat completion with content and remembers
// the body of each request. It is the only OpenRouter the tests talk to.
type fakeOpenRouter struct {
	mutex   sync.Mutex
	content string
	bodies  []string
}

func startFakeOpenRouter(t *testing.T, content string) (*fakeOpenRouter, string) {
	t.Helper()
	fake := &fakeOpenRouter{content: content}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	return fake, server.URL
}

func (f *fakeOpenRouter) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mutex.Lock()
	f.bodies = append(f.bodies, string(body))
	f.mutex.Unlock()
	content := must(json.Marshal(f.content))
	w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":` + string(content) + `}}]}`))
}

func (f *fakeOpenRouter) requests() []string {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return append([]string{}, f.bodies...)
}

func llmReasoning(baseURL string) agentReasoningConfig {
	return agentReasoningConfig{name: "llm", openRouter: openRouterConfig{
		settings:  openrouter.Settings{BaseURL: baseURL, Key: "sk-or-fake", Model: "google/gemma-4-31b-it:free", FallbackModel: "mistralai/mistral-nemo"},
		callLimit: 20,
	}}
}

type proposing struct{}

func (proposing) Consider(context.Context, agent.Fact) (agent.Proposal, bool, error) {
	rationale := must(suggestion.NewRationale("Texto da regra.", must(suggestion.NewCheckedPoint("Retorno da carteira", "0,10%"))))
	return agent.Propose(suggestion.ReviewPerformanceReport, rationale), true, nil
}

func TestReasoningDecorators(t *testing.T) {
	ana := must(agentsuser.NewID(uuid.New()))
	fact := must(agent.NewFact(must(suggestion.NewOrigin(uuid.New(), "PositionRecorded", time.Now())), ana, agent.NewData(nil)))
	discard := slog.New(slog.DiscardHandler)
	tests := []struct {
		name     string
		choice   string
		want     string
		requests int
	}{
		{"should build no client and keep the text of the rule with rules", "rules", "Texto da regra.", 0},
		{"should word the organization suggestions through OpenRouter with llm", "llm", "A carteira rendeu 0,10%.", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, baseURL := startFakeOpenRouter(t, "A carteira rendeu 0,10%.")
			decorate := must(reasoningDecorators[tt.choice](llmReasoning(baseURL).openRouter, discard))
			watcher := agent.New(must(suggestion.NewAgentKey("benchmark-watcher")), suggestion.Organization, proposing{}, "PositionRecorded").DecoratedBy(decorate)

			proposal, proposed, err := watcher.Consider(t.Context(), fact)

			if err != nil || !proposed || proposal.Rationale().Text() != tt.want {
				t.Errorf("Consider() = %q, %v, %v, want %q", proposal.Rationale().Text(), proposed, err, tt.want)
			}
			if got := len(fake.requests()); got != tt.requests {
				t.Errorf("requests to OpenRouter = %d, want %d", got, tt.requests)
			}
		})
	}
	t.Run("should know a decorator for every reasoning that the configuration accepts", func(t *testing.T) {
		for value, choice := range agentReasonings {
			if _, known := reasoningDecorators[choice.name]; !known {
				t.Errorf("reasoningDecorators[%s], for AGENT_REASONING=%q, is missing", choice.name, value)
			}
		}
	})
}

type wordedScenario struct {
	db       *sql.DB
	investor shared.InvestorID
	model    *fakeOpenRouter
}

func startWordedScenario(t *testing.T, content string) wordedScenario {
	t.Helper()
	db := postgrestest.New(t)
	discard := slog.New(slog.DiscardHandler)
	model, baseURL := startFakeOpenRouter(t, content)
	wiring := must(newOutbox(db, discard, outbox.Config{MaxWorkers: 2, JobTimeout: 5 * time.Second, PollInterval: 20 * time.Millisecond, Logger: discard}))
	measurer := measureperformance.New(persistence.NewHistory(db), mockbank.CDI{}, time.Now)
	dependencies := agentsDependencies{db: db, measurer: measurer, drift: newDriftMeasurer(db), wiring: wiring, allocation: "off", reasoning: llmReasoning(baseURL), log: discard, now: time.Now}
	if _, err := newAgents(dependencies); err != nil {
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
	return wordedScenario{db: db, investor: investor, model: model}
}

func (s wordedScenario) storedRationale(t *testing.T) string {
	t.Helper()
	await(t, s.db, "deliveries to the agents completed", agentDeliveries+` AND state = 'completed'`, 2)
	await(t, s.db, "deliveries retryable or discarded", failedDeliveries, 0)
	await(t, s.db, "suggestions stored", `SELECT count(*) FROM agent_suggestions`, 1)
	var rationale string
	if err := s.db.QueryRowContext(t.Context(), `SELECT rationale FROM agent_suggestions`).Scan(&rationale); err != nil {
		t.Fatalf("read the suggestion: %v", err)
	}
	return rationale
}

func (s wordedScenario) requireOnlyCheckedPointsSent(t *testing.T) {
	t.Helper()
	requests := s.model.requests()
	if len(requests) == 0 {
		t.Fatal("the model was never asked")
	}
	for _, body := range requests {
		for _, private := range []string{s.investor.String(), "Banco Mock", "CDB", "benchmark-watcher"} {
			if strings.Contains(body, private) {
				t.Errorf("the request to the model carries %q: %s", private, body)
			}
		}
	}
}

func TestBenchmarkWatcherWordedByTheModelThroughTheQueue(t *testing.T) {
	const worded = "A sua carteira rendeu 0,10% no período, abaixo do CDI."
	scenario := startWordedScenario(t, worded)

	t.Run("should store one suggestion with the text of the model, built from the checked points only", func(t *testing.T) {
		if rationale := scenario.storedRationale(t); rationale != worded {
			t.Errorf("rationale = %q, want the text of the model %q", rationale, worded)
		}
		scenario.requireOnlyCheckedPointsSent(t)
	})
}

func TestBenchmarkWatcherRefusesARecommendationOfTheModelThroughTheQueue(t *testing.T) {
	scenario := startWordedScenario(t, "Venda o CDB: a sua carteira rendeu 0,10% no período.")

	t.Run("should store the suggestion with the text of the rule when the model recommends selling", func(t *testing.T) {
		rationale := scenario.storedRationale(t)

		if !strings.HasPrefix(rationale, "Nos últimos 30 dias a sua carteira rendeu 0,10% e o CDI rendeu ") {
			t.Errorf("rationale = %q, want the text of the rule", rationale)
		}
		scenario.requireOnlyCheckedPointsSent(t)
	})
}
