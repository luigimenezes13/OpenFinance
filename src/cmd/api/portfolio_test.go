package main

import (
	"log/slog"
	"testing"
)

func TestNewPortfolio(t *testing.T) {
	tests := []struct {
		name          string
		provider      string
		wantAvailable bool
	}{
		{"should serve the mock portfolio with the mock provider", "mock", true},
		{"should serve no portfolio with pluggy, which reads no investments yet", "pluggy", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newPortfolio(config{provider: tt.provider}, nil, slog.New(slog.DiscardHandler))
			if (got != nil) != tt.wantAvailable {
				t.Errorf("newPortfolio(%s) = %v, want available %v", tt.provider, got, tt.wantAvailable)
			}
		})
	}
}
