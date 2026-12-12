package openrouter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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
	wordedText    = "O CDI rendeu 1,01% no período."
)

var (
	watcher = must(suggestion.NewAgentKey("benchmark-watcher"))
	checked = must(suggestion.NewRationale("Texto da regra.",
		must(suggestion.NewCheckedPoint("Janela", "01/11/2026 a 01/12/2026")),
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%")),
		must(suggestion.NewCheckedPoint("Retorno do CDI", "1,01%")),
	)).Points()
	discard = slog.New(slog.DiscardHandler)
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

func chosenWithUsage(content, usage string) answer {
	return answer{http.StatusOK, `{"choices":[{"message":{"role":"assistant","content":` + string(must(json.Marshal(content))) + `}}],"usage":` + usage + `}`}
}

var (
	rateLimited = answer{http.StatusTooManyRequests, `{"error":{"message":"Rate limit exceeded: free-models-per-day"}}`}
	broken      = answer{status: -1}
)

// openRouter answers each request with the next answer, repeating the last
// one, and remembers every request. The broken answer drops the connection.
type openRouter struct {
	mutex    sync.Mutex
	answers  []answer
	received []received
}

func (o *openRouter) start(t *testing.T, limit int, log *slog.Logger, answers ...answer) *openrouter.Client {
	t.Helper()
	o.answers = answers
	server := httptest.NewServer(http.HandlerFunc(o.serve))
	t.Cleanup(server.Close)
	settings := openrouter.Settings{BaseURL: server.URL + "/", Key: testKey, Model: primary, FallbackModel: fallback}
	return openrouter.New(settings, must(openrouter.NewCallBudget(limit)), log)
}

func (o *openRouter) serve(w http.ResponseWriter, r *http.Request) {
	next := o.record(r)
	if next == broken {
		connection, _, _ := w.(http.Hijacker).Hijack()
		connection.Close()
		return
	}
	w.WriteHeader(next.status)
	w.Write([]byte(next.body))
}

func (o *openRouter) record(r *http.Request) answer {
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
	defer o.mutex.Unlock()
	o.received = append(o.received, got)
	return o.answers[min(len(o.received), len(o.answers))-1]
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

func word(t *testing.T, client *openrouter.Client) (string, error) {
	return client.Word(t.Context(), watcher, suggestion.ReviewPerformanceReport, checked)
}

func TestClientWord(t *testing.T) {
	t.Run("should ask the chat completions of the primary model with the key and only the checked points", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, chosen("  A carteira rendeu 0,42% e o CDI rendeu 1,01%.  "))

		text, err := word(t, client)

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
	t.Run("should never ask for more than 300 tokens, the fallback included", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, rateLimited, chosen(wordedText))

		word(t, client)

		for _, request := range server.received {
			if request.MaxTokens < 1 || request.MaxTokens > 300 {
				t.Errorf("max_tokens of %s = %d, want at most 300", request.Model, request.MaxTokens)
			}
		}
	})
	t.Run("should ask the fallback model once when the primary is rate limited", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, rateLimited, chosen(wordedText))

		text, err := word(t, client)

		if err != nil || text != wordedText {
			t.Errorf("Word() = %q, %v, want the text of the fallback", text, err)
		}
		if diff := cmp.Diff([]string{primary, fallback}, server.models()); diff != "" {
			t.Errorf("models asked mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should fail when the fallback fails too", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, rateLimited, answer{http.StatusBadGateway, ``})

		if _, err := word(t, client); err == nil || server.calls() != 2 {
			t.Errorf("Word() error = %v after %d calls, want an error after two", err, server.calls())
		}
	})
	noFallback := []struct {
		name    string
		failure answer
	}{
		{"should not ask the fallback when the primary answers 500", answer{http.StatusInternalServerError, `{"error":{"message":"down"}}`}},
		{"should not ask the fallback when the primary answers 502", answer{http.StatusBadGateway, ``}},
		{"should not ask the fallback when the primary refuses the key", answer{http.StatusUnauthorized, `{"error":{"message":"No auth credentials found"}}`}},
		{"should not ask the fallback when the primary answers no choice", answer{http.StatusOK, `{"choices":[]}`}},
		{"should not ask the fallback when the primary answers a blank content", chosen("   ")},
		{"should not ask the fallback when the primary answers something unreadable", answer{http.StatusOK, `not json`}},
		{"should not ask the fallback when the connection to the primary breaks", broken},
	}
	for _, tt := range noFallback {
		t.Run(tt.name, func(t *testing.T) {
			server := &openRouter{}
			client := server.start(t, 20, discard, tt.failure, chosen(wordedText))

			text, err := word(t, client)

			if err == nil {
				t.Errorf("Word() = %q, want an error", text)
			}
			if diff := cmp.Diff([]string{primary}, server.models()); diff != "" {
				t.Errorf("models asked mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should never put the key in the error of a refused key", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, answer{http.StatusUnauthorized, `{"error":{"message":"No auth credentials found"}}`})

		_, err := word(t, client)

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
		client := server.start(t, 3, discard, rateLimited)

		_, first := word(t, client)
		_, second := word(t, client)
		_, third := word(t, client)

		if errors.Is(first, openrouter.ErrBudgetExhausted) || !errors.Is(second, openrouter.ErrBudgetExhausted) || !errors.Is(third, openrouter.ErrBudgetExhausted) {
			t.Errorf("Word() errors = %v, %v, %v, want the budget exhausted on the second and third", first, second, third)
		}
		if server.calls() != 3 {
			t.Errorf("calls = %d, want 3", server.calls())
		}
	})
	t.Run("should refuse the 21st call without reaching the server even when every call succeeds", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 20, discard, chosen(wordedText))
		for call := range 20 {
			if _, err := word(t, client); err != nil {
				t.Fatalf("call %d: Word() error = %v, want nil", call+1, err)
			}
		}

		_, err := word(t, client)

		if !errors.Is(err, openrouter.ErrBudgetExhausted) || server.calls() != 20 {
			t.Errorf("21st Word() error = %v after %d calls, want the budget exhausted after 20", err, server.calls())
		}
	})
	t.Run("should spend the budget once per call when words are asked at the same time", func(t *testing.T) {
		server := &openRouter{}
		client := server.start(t, 5, discard, chosen(wordedText))
		var wait sync.WaitGroup
		for range 20 {
			wait.Go(func() { word(t, client) })
		}
		wait.Wait()

		if server.calls() != 5 {
			t.Errorf("calls = %d, want 5", server.calls())
		}
	})
	t.Run("should build a budget from 1 to 20 calls", func(t *testing.T) {
		for _, limit := range []int{1, 20} {
			if _, err := openrouter.NewCallBudget(limit); err != nil {
				t.Errorf("NewCallBudget(%d) error = %v, want nil", limit, err)
			}
		}
	})
	for _, limit := range []int{0, -1, 21, 1000} {
		t.Run("should refuse a budget that is not from 1 to 20 calls", func(t *testing.T) {
			if _, err := openrouter.NewCallBudget(limit); !errors.Is(err, openrouter.ErrCallLimit) {
				t.Errorf("NewCallBudget(%d) error = %v, want %v", limit, err, openrouter.ErrCallLimit)
			}
		})
	}
}

func TestClientCostLog(t *testing.T) {
	const prompt = "Pontos conferidos"
	tests := []struct {
		name    string
		answers []answer
		want    []string
	}{
		{
			"should log the model, the tokens and the cost the API reported",
			[]answer{chosenWithUsage(wordedText, `{"prompt_tokens":123,"completion_tokens":31,"total_tokens":154,"cost":0.0000123}`)},
			[]string{"level=INFO", "model=" + primary, "prompt_tokens=123", "completion_tokens=31", "cost=0.0000123"},
		},
		{
			"should log an absent cost as absent",
			[]answer{chosenWithUsage(wordedText, `{"prompt_tokens":123,"completion_tokens":31}`)},
			[]string{"level=INFO", "model=" + primary, "prompt_tokens=123", "completion_tokens=31", "cost=absent"},
		},
		{
			"should log absent tokens and cost when the API reports no usage",
			[]answer{chosen(wordedText)},
			[]string{"level=INFO", "prompt_tokens=absent", "completion_tokens=absent", "cost=absent"},
		},
		{
			"should log the cost of the fallback model that answered",
			[]answer{rateLimited, chosenWithUsage(wordedText, `{"prompt_tokens":120,"completion_tokens":20,"cost":0.00004}`)},
			[]string{"level=INFO", "model=" + fallback, "prompt_tokens=120", "completion_tokens=20", "cost=0.00004"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logged bytes.Buffer
			server := &openRouter{}
			client := server.start(t, 20, slog.New(slog.NewTextHandler(&logged, nil)), tt.answers...)

			if _, err := word(t, client); err != nil {
				t.Fatalf("Word() error = %v, want nil", err)
			}

			line := logged.String()
			for _, want := range tt.want {
				if !strings.Contains(line, want) {
					t.Errorf("log = %q, want it to carry %q", line, want)
				}
			}
			for _, private := range []string{testKey, "Bearer", prompt, wordedText} {
				if strings.Contains(line, private) {
					t.Errorf("log = %q, want it without %q", line, private)
				}
			}
		})
	}
	t.Run("should log no cost for a call that failed", func(t *testing.T) {
		var logged bytes.Buffer
		server := &openRouter{}
		client := server.start(t, 20, slog.New(slog.NewTextHandler(&logged, nil)), answer{http.StatusInternalServerError, ``})

		word(t, client)

		if strings.Contains(logged.String(), "cost=") {
			t.Errorf("log = %q, want no cost line", logged.String())
		}
	})
}

func TestClientDeadline(t *testing.T) {
	t.Run("should give up when the context runs out of time and not ask the fallback", func(t *testing.T) {
		release := make(chan struct{})
		var mutex sync.Mutex
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mutex.Lock()
			calls++
			mutex.Unlock()
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(release) })
		client := openrouter.New(openrouter.Settings{BaseURL: server.URL, Key: testKey, Model: primary, FallbackModel: fallback}, must(openrouter.NewCallBudget(20)), discard)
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
		mutex.Lock()
		defer mutex.Unlock()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})
}
