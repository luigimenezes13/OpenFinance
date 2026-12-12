package main

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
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
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadConfig(env(tt.changes))
			if err != nil {
				t.Fatalf("loadConfig(%v) error = %v, want nil", tt.changes, err)
			}
			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(config{})); diff != "" {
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
