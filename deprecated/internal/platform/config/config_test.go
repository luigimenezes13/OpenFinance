package config_test

import (
	"testing"
	"time"

	"github.com/luigimenezes13/financial-manager/internal/platform/config"
)

func setRequired(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("GOOGLE_CLIENT_ID", "client-id")
	t.Setenv("OPENFINANCE_PROVIDER", "mock")
}

func setPluggy(t *testing.T) {
	setRequired(t)
	t.Setenv("OPENFINANCE_PROVIDER", "pluggy")
	t.Setenv("PLUGGY_CLIENT_ID", "test-client-id")
	t.Setenv("PLUGGY_CLIENT_SECRET", "test-client-secret")
	t.Setenv("PLUGGY_BASE_URL", "")
}

func TestLoadOpenFinance(t *testing.T) {
	t.Run("should select the mock without asking for Pluggy credentials", func(t *testing.T) {
		setRequired(t)
		t.Setenv("PLUGGY_CLIENT_ID", "")
		t.Setenv("PLUGGY_CLIENT_SECRET", "")

		configuration, err := config.Load()

		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if configuration.OpenFinance.Provider != config.OpenFinanceProviderMock {
			t.Errorf("provider = %q, want mock", configuration.OpenFinance.Provider)
		}
	})

	t.Run("should select Pluggy with credentials and default the base URL to the public API", func(t *testing.T) {
		setPluggy(t)

		configuration, err := config.Load()

		if err != nil {
			t.Fatalf("load: %v", err)
		}
		openFinance := configuration.OpenFinance
		if openFinance.Provider != config.OpenFinanceProviderPluggy || openFinance.PluggyClientID != "test-client-id" || openFinance.PluggyClientSecret != "test-client-secret" {
			t.Errorf("open finance = %+v", openFinance)
		}
		if openFinance.PluggyBaseURL != "https://api.pluggy.ai" {
			t.Errorf("base URL = %q", openFinance.PluggyBaseURL)
		}
	})

	t.Run("should read PLUGGY_BASE_URL so a test can point at a fake server", func(t *testing.T) {
		setPluggy(t)
		t.Setenv("PLUGGY_BASE_URL", "http://127.0.0.1:9999")

		configuration, err := config.Load()

		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if configuration.OpenFinance.PluggyBaseURL != "http://127.0.0.1:9999" {
			t.Errorf("base URL = %q", configuration.OpenFinance.PluggyBaseURL)
		}
	})

	for _, refused := range []struct{ name, variable, value string }{
		{"should refuse to start without OPENFINANCE_PROVIDER", "OPENFINANCE_PROVIDER", ""},
		{"should refuse an unknown provider", "OPENFINANCE_PROVIDER", "belvo"},
		{"should refuse Pluggy without a client id", "PLUGGY_CLIENT_ID", ""},
		{"should refuse Pluggy without a client secret", "PLUGGY_CLIENT_SECRET", ""},
	} {
		t.Run(refused.name, func(t *testing.T) {
			setPluggy(t)
			t.Setenv(refused.variable, refused.value)

			if _, err := config.Load(); err == nil {
				t.Fatalf("%s=%q was accepted", refused.variable, refused.value)
			}
		})
	}
}

func TestLoadOutbox(t *testing.T) {
	t.Run("should default to ten workers and a thirty second job timeout", func(t *testing.T) {
		setRequired(t)
		t.Setenv("OUTBOX_MAX_WORKERS", "")
		t.Setenv("OUTBOX_JOB_TIMEOUT", "")

		configuration, err := config.Load()

		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if configuration.OutboxMaxWorkers != 10 || configuration.OutboxJobTimeout != 30*time.Second {
			t.Errorf("outbox = %d workers, %s timeout", configuration.OutboxMaxWorkers, configuration.OutboxJobTimeout)
		}
	})

	t.Run("should read the workers and the job timeout from the environment", func(t *testing.T) {
		setRequired(t)
		t.Setenv("OUTBOX_MAX_WORKERS", "4")
		t.Setenv("OUTBOX_JOB_TIMEOUT", "2m")

		configuration, err := config.Load()

		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if configuration.OutboxMaxWorkers != 4 || configuration.OutboxJobTimeout != 2*time.Minute {
			t.Errorf("outbox = %d workers, %s timeout", configuration.OutboxMaxWorkers, configuration.OutboxJobTimeout)
		}
	})

	for _, invalid := range []struct{ name, variable, value string }{
		{"should refuse zero workers", "OUTBOX_MAX_WORKERS", "0"},
		{"should refuse workers that are not a number", "OUTBOX_MAX_WORKERS", "ten"},
		{"should refuse a job timeout without a unit", "OUTBOX_JOB_TIMEOUT", "30"},
		{"should refuse a negative job timeout", "OUTBOX_JOB_TIMEOUT", "-5s"},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(invalid.variable, invalid.value)

			if _, err := config.Load(); err == nil {
				t.Fatalf("%s=%q was accepted", invalid.variable, invalid.value)
			}
		})
	}
}
