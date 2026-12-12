package main

import (
	"errors"
	"fmt"
	"strings"
)

type config struct {
	databaseURL    string
	googleClientID string
	origins        []string
	addr           string

	provider           string
	pluggyClientID     string
	pluggyClientSecret string
	pluggyBaseURL      string

	benchmarkBaseURL string

	allocationSuggestion string

	reasoning agentReasoningConfig
}

// loadConfig reads the configuration through getenv. The provider has no
// default, so a process never shows mock money by accident.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		databaseURL:          getenv("DATABASE_URL"),
		googleClientID:       getenv("GOOGLE_CLIENT_ID"),
		origins:              splitList(getenv("CORS_ALLOWED_ORIGINS")),
		addr:                 getenv("HTTP_ADDR"),
		provider:             getenv("OPENFINANCE_PROVIDER"),
		pluggyClientID:       getenv("PLUGGY_CLIENT_ID"),
		pluggyClientSecret:   getenv("PLUGGY_CLIENT_SECRET"),
		pluggyBaseURL:        getenv("PLUGGY_BASE_URL"),
		benchmarkBaseURL:     getenv("BENCHMARK_BASE_URL"),
		allocationSuggestion: getenv("ALLOCATION_SUGGESTION"),
	}
	if c.addr == "" {
		c.addr = ":8080"
	}
	if c.pluggyBaseURL == "" {
		c.pluggyBaseURL = "https://api.pluggy.ai"
	}
	if c.benchmarkBaseURL == "" {
		c.benchmarkBaseURL = "https://api.bcb.gov.br"
	}
	if c.allocationSuggestion == "" {
		c.allocationSuggestion = "off"
	}

	if c.databaseURL == "" {
		return config{}, errors.New("DATABASE_URL is required")
	}
	if c.googleClientID == "" {
		return config{}, errors.New("GOOGLE_CLIENT_ID is required")
	}
	if c.provider != "mock" && c.provider != "pluggy" {
		return config{}, fmt.Errorf("OPENFINANCE_PROVIDER must be mock or pluggy, got %q", c.provider)
	}
	if c.provider == "pluggy" && (c.pluggyClientID == "" || c.pluggyClientSecret == "") {
		return config{}, errors.New("OPENFINANCE_PROVIDER=pluggy requires PLUGGY_CLIENT_ID and PLUGGY_CLIENT_SECRET")
	}
	if err := requireChargingOff(getenv("PERFORMANCE_FEE_CHARGING")); err != nil {
		return config{}, err
	}
	if _, known := allocationFeatures[c.allocationSuggestion]; !known {
		return config{}, fmt.Errorf("ALLOCATION_SUGGESTION must be on or off, got %q", c.allocationSuggestion)
	}
	reasoning, err := loadAgentReasoning(getenv)
	if err != nil {
		return config{}, err
	}
	c.reasoning = reasoning
	return c, nil
}

// performanceFeeCharging is what each value of PERFORMANCE_FEE_CHARGING
// means. The fee is only calculated: on is refused, because charging it is
// not a switch but a change of code that waits on a decision and a legal
// opinion.
var performanceFeeCharging = map[string]error{
	"":    nil,
	"off": nil,
	"on": errors.New("PERFORMANCE_FEE_CHARGING=on is refused: charging the performance fee is not implemented, " +
		"and turning it on is a product decision that depends on a legal opinion (Res. CVM 19, art. 16), " +
		"so it cannot be enabled by an environment variable; leave it unset or off"),
}

func requireChargingOff(value string) error {
	refusal, known := performanceFeeCharging[value]
	if !known {
		return fmt.Errorf("PERFORMANCE_FEE_CHARGING must be off or unset, got %q", value)
	}
	return refusal
}

func splitList(s string) []string {
	var items []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
