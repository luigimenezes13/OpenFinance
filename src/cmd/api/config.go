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
}

// loadConfig reads the configuration through getenv. The provider has no
// default, so a process never shows mock money by accident.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		databaseURL:        getenv("DATABASE_URL"),
		googleClientID:     getenv("GOOGLE_CLIENT_ID"),
		origins:            splitList(getenv("CORS_ALLOWED_ORIGINS")),
		addr:               getenv("HTTP_ADDR"),
		provider:           getenv("OPENFINANCE_PROVIDER"),
		pluggyClientID:     getenv("PLUGGY_CLIENT_ID"),
		pluggyClientSecret: getenv("PLUGGY_CLIENT_SECRET"),
		pluggyBaseURL:      getenv("PLUGGY_BASE_URL"),
		benchmarkBaseURL:   getenv("BENCHMARK_BASE_URL"),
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
	return c, nil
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
