package main

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/openrouter"
)

// env returns a getenv that reads the base variables with changes applied.
func env(changes map[string]string) func(string) string {
	vars := map[string]string{
		"DATABASE_URL":         "postgres://localhost/test",
		"GOOGLE_CLIENT_ID":     "client-id",
		"OPENFINANCE_PROVIDER": "mock",
	}
	for name, value := range changes {
		vars[name] = value
	}
	return func(name string) string { return vars[name] }
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		changes map[string]string
		want    config
	}{
		{
			name: "should fill in the defaults",
			want: config{
				databaseURL:          "postgres://localhost/test",
				googleClientID:       "client-id",
				addr:                 ":8080",
				provider:             "mock",
				pluggyBaseURL:        "https://api.pluggy.ai",
				benchmarkBaseURL:     "https://api.bcb.gov.br",
				allocationSuggestion: "off",
				reasoning:            agentReasoningConfig{name: "rules"},
			},
		},
		{
			name: "should read every variable",
			changes: map[string]string{
				"CORS_ALLOWED_ORIGINS":  "https://app.example.com, http://localhost:3000,",
				"HTTP_ADDR":             ":18080",
				"OPENFINANCE_PROVIDER":  "pluggy",
				"PLUGGY_CLIENT_ID":      "id",
				"PLUGGY_CLIENT_SECRET":  "secret",
				"PLUGGY_BASE_URL":       "http://127.0.0.1:9999",
				"BENCHMARK_BASE_URL":    "http://127.0.0.1:9998",
				"ALLOCATION_SUGGESTION": "on",
			},
			want: config{
				databaseURL:          "postgres://localhost/test",
				googleClientID:       "client-id",
				addr:                 ":18080",
				origins:              []string{"https://app.example.com", "http://localhost:3000"},
				provider:             "pluggy",
				pluggyClientID:       "id",
				pluggyClientSecret:   "secret",
				pluggyBaseURL:        "http://127.0.0.1:9999",
				benchmarkBaseURL:     "http://127.0.0.1:9998",
				allocationSuggestion: "on",
				reasoning:            agentReasoningConfig{name: "rules"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(tt.changes))
			if err != nil {
				t.Fatalf("loadConfig(%v) error = %v, want nil", tt.changes, err)
			}
			if diff := cmp.Diff(tt.want, got, configTypes); diff != "" {
				t.Errorf("loadConfig(%v) mismatch (-want +got):\n%s", tt.changes, diff)
			}
		})
	}
}

func TestLoadConfigRefuses(t *testing.T) {
	tests := []struct {
		name    string
		changes map[string]string
		want    string
	}{
		{"should refuse to start without a database", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL"},
		{"should refuse to start without a Google client", map[string]string{"GOOGLE_CLIENT_ID": ""}, "GOOGLE_CLIENT_ID"},
		{"should refuse to start without a provider", map[string]string{"OPENFINANCE_PROVIDER": ""}, "OPENFINANCE_PROVIDER"},
		{"should refuse a provider it does not know", map[string]string{"OPENFINANCE_PROVIDER": "Mock"}, "OPENFINANCE_PROVIDER"},
		{
			"should refuse pluggy without a client id",
			map[string]string{"OPENFINANCE_PROVIDER": "pluggy", "PLUGGY_CLIENT_SECRET": "secret"},
			"PLUGGY_CLIENT_ID",
		},
		{
			"should refuse pluggy without a client secret",
			map[string]string{"OPENFINANCE_PROVIDER": "pluggy", "PLUGGY_CLIENT_ID": "id"},
			"PLUGGY_CLIENT_SECRET",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(tt.changes))
			if err == nil {
				t.Fatalf("loadConfig(%v) = %+v, want an error", tt.changes, got)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("loadConfig(%v) error = %q, want it to name %s", tt.changes, err, tt.want)
			}
		})
	}
}

func TestLoadConfigPerformanceFeeCharging(t *testing.T) {
	accepted := []struct {
		name  string
		value string
	}{
		{"should accept no value, which is off", ""},
		{"should accept off", "off"},
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := loadConfig(env(map[string]string{"PERFORMANCE_FEE_CHARGING": tt.value})); err != nil {
				t.Errorf("loadConfig(PERFORMANCE_FEE_CHARGING=%q) error = %v, want nil", tt.value, err)
			}
		})
	}

	refused := []struct {
		name  string
		value string
		want  []string
	}{
		{
			"should refuse on, because charging is not implemented and is not a switch",
			"on",
			[]string{"PERFORMANCE_FEE_CHARGING=on", "not implemented", "product decision", "legal opinion", "Res. CVM 19, art. 16", "cannot be enabled by an environment variable"},
		},
		{"should refuse a value it does not know", "true", []string{"PERFORMANCE_FEE_CHARGING", "off", `"true"`}},
		{"should refuse a value in another case", "OFF", []string{"PERFORMANCE_FEE_CHARGING", `"OFF"`}},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(map[string]string{"PERFORMANCE_FEE_CHARGING": tt.value}))
			if err == nil {
				t.Fatalf("loadConfig(PERFORMANCE_FEE_CHARGING=%q) = %+v, want an error", tt.value, got)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("loadConfig(PERFORMANCE_FEE_CHARGING=%q) error = %q, want it to say %q", tt.value, err, want)
				}
			}
		})
	}
}

func TestLoadConfigAllocationSuggestion(t *testing.T) {
	accepted := []struct {
		name  string
		value string
		want  string
	}{
		{"should leave the allocation off with no value", "", "off"},
		{"should leave the allocation off with off", "off", "off"},
		{"should turn the allocation on with on", "on", "on"},
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(map[string]string{"ALLOCATION_SUGGESTION": tt.value}))
			if err != nil || got.allocationSuggestion != tt.want {
				t.Errorf("loadConfig(ALLOCATION_SUGGESTION=%q) = %q, %v, want %q", tt.value, got.allocationSuggestion, err, tt.want)
			}
		})
	}

	for _, value := range []string{"true", "ON", "1", "yes"} {
		t.Run("should refuse to start with a value it does not know, such as "+value, func(t *testing.T) {
			got, err := loadConfig(env(map[string]string{"ALLOCATION_SUGGESTION": value}))
			if err == nil {
				t.Fatalf("loadConfig(ALLOCATION_SUGGESTION=%q) = %+v, want an error", value, got)
			}
			for _, want := range []string{"ALLOCATION_SUGGESTION", "on", "off", `"` + value + `"`} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("loadConfig(ALLOCATION_SUGGESTION=%q) error = %q, want it to say %q", value, err, want)
				}
			}
		})
	}
}

var configTypes = cmp.AllowUnexported(config{}, agentReasoningConfig{}, openRouterConfig{})

const fakeKey = "sk-or-fake-key-for-tests"

func TestLoadConfigAgentReasoning(t *testing.T) {
	llmDefaults := agentReasoningConfig{name: "llm", openRouter: openRouterConfig{
		settings: openrouter.Settings{
			BaseURL:       "https://openrouter.ai/api/v1",
			Key:           fakeKey,
			Model:         "google/gemma-4-31b-it:free",
			FallbackModel: "mistralai/mistral-nemo",
		},
		callLimit: 20,
	}}
	accepted := []struct {
		name    string
		changes map[string]string
		want    agentReasoningConfig
	}{
		{"should reason by rules with no value", map[string]string{}, agentReasoningConfig{name: "rules"}},
		{"should reason by rules with rules", map[string]string{"AGENT_REASONING": "rules"}, agentReasoningConfig{name: "rules"}},
		{
			"should ignore every OpenRouter variable with rules",
			map[string]string{"AGENT_REASONING": "rules", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": "zero", "OPENROUTER_MODEL": "other"},
			agentReasoningConfig{name: "rules"},
		},
		{"should fill in the OpenRouter defaults with llm", map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey}, llmDefaults},
		{
			"should read every OpenRouter variable with llm",
			map[string]string{
				"AGENT_REASONING":           "llm",
				"OPENROUTER_API_KEY":        fakeKey,
				"OPENROUTER_MODEL":          "example/primary-model-of-the-test",
				"OPENROUTER_FALLBACK_MODEL": "example/fallback-model-of-the-test",
				"OPENROUTER_CALL_LIMIT":     "5",
				"OPENROUTER_BASE_URL":       "http://127.0.0.1:9997",
			},
			agentReasoningConfig{name: "llm", openRouter: openRouterConfig{
				settings:  openrouter.Settings{BaseURL: "http://127.0.0.1:9997", Key: fakeKey, Model: "example/primary-model-of-the-test", FallbackModel: "example/fallback-model-of-the-test"},
				callLimit: 5,
			}},
		},
	}
	for _, limit := range []string{"1", "20"} {
		t.Run("should accept a call limit from 1 to 20, such as "+limit, func(t *testing.T) {
			if _, err := loadConfig(env(map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": limit})); err != nil {
				t.Errorf("loadConfig(OPENROUTER_CALL_LIMIT=%s) error = %v, want nil", limit, err)
			}
		})
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(tt.changes))
			if err != nil {
				t.Fatalf("loadConfig() error = %v, want nil", err)
			}
			if diff := cmp.Diff(tt.want, got.reasoning, configTypes); diff != "" {
				t.Errorf("reasoning mismatch (-want +got):\n%s", diff)
			}
		})
	}

	refused := []struct {
		name    string
		changes map[string]string
		want    []string
	}{
		{"should refuse llm without a key", map[string]string{"AGENT_REASONING": "llm"}, []string{"AGENT_REASONING=llm", "OPENROUTER_API_KEY"}},
		{"should refuse a reasoning it does not know", map[string]string{"AGENT_REASONING": "model"}, []string{"AGENT_REASONING", "rules", "llm", `"model"`}},
		{"should refuse a reasoning in another case", map[string]string{"AGENT_REASONING": "LLM"}, []string{"AGENT_REASONING", `"LLM"`}},
		{"should refuse a call limit of zero", map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": "0"}, []string{"OPENROUTER_CALL_LIMIT", "from 1 to 20", `"0"`}},
		{"should refuse a call limit above the ceiling of 20", map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": "21"}, []string{"OPENROUTER_CALL_LIMIT", "from 1 to 20", "only lower", `"21"`}},
		{"should refuse a negative call limit", map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": "-3"}, []string{"OPENROUTER_CALL_LIMIT", `"-3"`}},
		{"should refuse a call limit that is no integer", map[string]string{"AGENT_REASONING": "llm", "OPENROUTER_API_KEY": fakeKey, "OPENROUTER_CALL_LIMIT": "twenty"}, []string{"OPENROUTER_CALL_LIMIT", `"twenty"`}},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadConfig(env(tt.changes))
			if err == nil {
				t.Fatalf("loadConfig(%v) error = nil, want an error", tt.changes)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("loadConfig(%v) error = %q, want it to say %q", tt.changes, err, want)
				}
			}
			if strings.Contains(err.Error(), fakeKey) {
				t.Errorf("loadConfig(%v) error = %q, want it without the key", tt.changes, err)
			}
		})
	}
}
