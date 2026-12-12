package openrouter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/openrouter"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

const (
	testKey       = "sk-or-test-0123456789"
	primary       = "google/gemma-4-31b-it:free"
	fallback      = "mistralai/mistral-nemo"
	investorID    = "7d1c4c1e-0000-4000-8000-0000000000a1"
	holdingName   = "CDB Banco Mock 2028"
	institutionOf = "Banco Mock"
)

var (
	watcher = must(suggestion.NewAgentKey("benchmark-watcher"))
	checked = must(suggestion.NewRationale("Texto da regra.",
		must(suggestion.NewCheckedPoint("Janela", "01/11/2026 a 01/12/2026")),
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%")),
		must(suggestion.NewCheckedPoint("Retorno do CDI", "1,01%")),
	)).Points()
)

type received struct {
	Path          string
	Authorization string
	Model         string
	MaxTokens     int
	Temperature   json.Number
	Roles         []string
	User          string
	Raw           string
}

type answer struct {
	status int
	body   string
}

func chosen(content string) answer {
	return answer{http.StatusOK, `{"choices":[{"message":{"role":"assistant","content":` + string(must(json.Marshal(content))) + `}}]}`}
}

// openRouter answers each request with the next answer, repeating the last
// one, and remembers every request.
type openRouter struct {
	mutex    sync.Mutex
	answers  []answer
	received []received
}

func (o *openRouter) start(t *testing.T, limit int, answers ...answer) *openrouter.Client {
	t.Helper()
	o.answers = answers
	server := httptest.NewServer(http.HandlerFunc(o.serve))
	t.Cleanup(server.Close)
	return openrouter.New(openrouter.Settings{BaseURL: server.URL + "/", Key: testKey, Model: primary, FallbackModel: fallback}, must(openrouter.NewCallBudget(limit)))
}

func (o *openRouter) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		Model       string      `json:"model"`
		MaxTokens   int         `json:"max_tokens"`
		Temperature json.Number `json:"temperature"`
		Messages    []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	json.Unmarshal(raw, &body)
	got := received{Path: r.URL.Path, Authorization: r.Header.Get("Authorization"), Model: body.Model, MaxTokens: body.MaxTokens, Temperature: body.Temperature, Raw: string(raw)}
	for _, message := range body.Messages {
		got.Roles = append(got.Roles, message.Role)
		got.User = message.Content
	}
	o.mutex.Lock()
	o.received = append(o.received, got)
	next := o.answers[min(len(o.received), len(o.answers))-1]
	o.mutex.Unlock()
	w.WriteHeader(next.status)
	w.Write([]byte(next.body))
}

func (o *openRouter) models() []string {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	models := []string{}
	for _, request := range o.received {
		models = append(models, request.Model)
	}
	return models
}

func (o *openRouter) calls() int {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return len(o.received)
}

func TestClientWord(t *testing.T) {
	t.Run("should ask the chat completions of the primary model with the key and only the checked points", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, chosen("  A carteira rendeu 0,42% e o CDI rendeu 1,01%.  "))

		text, err := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)

		if err != nil || text != "A carteira rendeu 0,42% e o CDI rendeu 1,01%." {
			t.Fatalf("Word() = %q, %v, want the content of the first choice", text, err)
		}
		got := server.received[0]
		want := received{
			Path:          "/chat/completions",
			Authorization: "Bearer " + testKey,
			Model:         primary,
			MaxTokens:     300,
			Temperature:   "0.2",
			Roles:         []string{"system", "user"},
			User:          "Pontos conferidos:\n- Janela: 01/11/2026 a 01/12/2026\n- Retorno da carteira: 0,42%\n- Retorno do CDI: 1,01%",
			Raw:           got.Raw,
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("request mismatch (-want +got):\n%s", diff)
		}
		for _, private := range []string{investorID, holdingName, institutionOf, "benchmark-watcher", "R$"} {
			if strings.Contains(got.Raw, private) {
				t.Errorf("request body carries %q: %s", private, got.Raw)
			}
		}
	})
	fallbacks := []struct {
		name    string
		failure answer
	}{
		{"should ask the fallback model once when the primary answers 500", answer{http.StatusInternalServerError, `{"error":{"message":"down"}}`}},
		{"should ask the fallback model once when the primary answers no choice", answer{http.StatusOK, `{"choices":[]}`}},
		{"should ask the fallback model once when the primary answers a blank content", chosen("   ")},
		{"should ask the fallback model once when the primary answers something unreadable", answer{http.StatusOK, `not json`}},
	}
	for _, tt := range fallbacks {
		t.Run(tt.name, func(t *testing.T) {
			server := &openRouter{}
			client := server.start(t, 20, tt.failure, chosen("O CDI rendeu 1,01%."))

			text, err := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)

			if err != nil || text != "O CDI rendeu 1,01%." {
				t.Errorf("Word() = %q, %v, want the text of the fallback", text, err)
			}
			if diff := cmp.Diff([]string{primary, fallback}, server.models()); diff != "" {
				t.Errorf("models asked mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should fail when the fallback fails too", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, answer{http.StatusBadGateway, ``})

		if _, err := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked); err == nil || server.calls() != 2 {
			t.Errorf("Word() error = %v after %d calls, want an error after two", err, server.calls())
		}
	})
	t.Run("should never put the key in the error of a refused key", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, answer{http.StatusUnauthorized, `{"error":{"message":"No auth credentials found"}}`})

		_, err := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)

		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("Word() error = %v, want the status 401", err)
		}
		if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "Bearer") {
			t.Errorf("Word() error = %q, want it without the key", err)
		}
	})
}

func TestClientCallBudget(t *testing.T) {
	t.Run("should count every attempt, the fallback included, and stop at the limit without calling", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 3, answer{http.StatusInternalServerError, ``})

		_, first := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)
		_, second := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)
		_, third := client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)

		if errors.Is(first, openrouter.ErrBudgetExhausted) || !errors.Is(second, openrouter.ErrBudgetExhausted) || !errors.Is(third, openrouter.ErrBudgetExhausted) {
			t.Errorf("Word() errors = %v, %v, %v, want the budget exhausted on the second and third", first, second, third)
		}
		if server.calls() != 3 {
			t.Errorf("calls = %d, want 3", server.calls())
		}
	})
	t.Run("should spend the budget once per call when words are asked at the same time", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 5, chosen("O CDI rendeu 1,01%."))
		var wait sync.WaitGroup
		for range 20 {
			wait.Go(func() { client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked) })
		}
		wait.Wait()

		if server.calls() != 5 {
			t.Errorf("calls = %d, want 5", server.calls())
		}
	})
	for _, limit := range []int{0, -1} {
		t.Run("should refuse a limit that is not positive", func(t *testing.T) {
			if _, err := openrouter.NewCallBudget(limit); !errors.Is(err, openrouter.ErrCallLimit) {
				t.Errorf("NewCallBudget(%d) error = %v, want %v", limit, err, openrouter.ErrCallLimit)
			}
		})
	}
}

func TestClientDeadline(t *testing.T) {
	t.Run("should give up when the context runs out of time", func(t *testing.T) {
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(release) })
		client := openrouter.New(openrouter.Settings{BaseURL: server.URL, Key: testKey, Model: primary, FallbackModel: fallback}, must(openrouter.NewCallBudget(20)))
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()

		started := time.Now()
		_, err := client.Word(ctx, watcher, suggestion.ReviewPerformanceReport, checked)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Word() error = %v, want %v", err, context.DeadlineExceeded)
		}
		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Errorf("Word() took %v, want it to stop at the deadline", elapsed)
		}
	})
}
