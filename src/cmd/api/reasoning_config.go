package main

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/openrouter"
)

const (
	defaultOpenRouterBaseURL       = "https://openrouter.ai/api/v1"
	defaultOpenRouterModel         = "google/gemma-4-31b-it:free"
	defaultOpenRouterFallbackModel = "mistralai/mistral-nemo"
	defaultOpenRouterCallLimit     = openrouter.MaxCalls
)

// agentReasoningConfig is how the agents reason: by rules alone, or by rules
// whose organization suggestions a model words through OpenRouter.
type agentReasoningConfig struct {
	name       string
	openRouter openRouterConfig
}

type openRouterConfig struct {
	settings  openrouter.Settings
	callLimit int
}

type agentReasoningChoice struct {
	name string
	load func(getenv func(string) string) (openRouterConfig, error)
}

// agentReasonings follow AGENT_REASONING. Rules, the default, read no
// OpenRouter variable at all.
var agentReasonings = map[string]agentReasoningChoice{
	"":      {name: "rules", load: ignoreOpenRouter},
	"rules": {name: "rules", load: ignoreOpenRouter},
	"llm":   {name: "llm", load: loadOpenRouter},
}

func loadAgentReasoning(getenv func(string) string) (agentReasoningConfig, error) {
	value := getenv("AGENT_REASONING")
	choice, known := agentReasonings[value]
	if !known {
		return agentReasoningConfig{}, fmt.Errorf("AGENT_REASONING must be rules or llm, got %q", value)
	}
	openRouter, err := choice.load(getenv)
	if err != nil {
		return agentReasoningConfig{}, err
	}
	return agentReasoningConfig{name: choice.name, openRouter: openRouter}, nil
}

func ignoreOpenRouter(func(string) string) (openRouterConfig, error) {
	return openRouterConfig{}, nil
}

var errMissingOpenRouterKey = errors.New("AGENT_REASONING=llm requires OPENROUTER_API_KEY: export it in the shell, never in a file")

func loadOpenRouter(getenv func(string) string) (openRouterConfig, error) {
	key := getenv("OPENROUTER_API_KEY")
	if key == "" {
		return openRouterConfig{}, errMissingOpenRouterKey
	}
	limit, err := callLimitOf(getenv("OPENROUTER_CALL_LIMIT"))
	if err != nil {
		return openRouterConfig{}, err
	}
	settings := openrouter.Settings{
		BaseURL:       valueOr(getenv("OPENROUTER_BASE_URL"), defaultOpenRouterBaseURL),
		Key:           key,
		Model:         valueOr(getenv("OPENROUTER_MODEL"), defaultOpenRouterModel),
		FallbackModel: valueOr(getenv("OPENROUTER_FALLBACK_MODEL"), defaultOpenRouterFallbackModel),
	}
	return openRouterConfig{settings: settings, callLimit: limit}, nil
}

func callLimitOf(value string) (int, error) {
	if value == "" {
		return defaultOpenRouterCallLimit, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 || limit > openrouter.MaxCalls {
		return 0, fmt.Errorf("OPENROUTER_CALL_LIMIT must be an integer from 1 to %d, a ceiling it can only lower, got %q", openrouter.MaxCalls, value)
	}
	return limit, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
