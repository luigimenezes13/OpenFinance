package main

import (
	"log/slog"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/api"
	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/pluggy"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
)

func TestProvidersOf(t *testing.T) {
	t.Run("should read the mock bank, the mock investments and the fixed CDI with the mock provider", func(t *testing.T) {
		got := providersOf["mock"](config{provider: "mock"}, nil)
		if got.ledger != ledger.Provider(mockbank.Bank{}) || got.investments != institution.Provider(mockbank.Investments{}) || got.benchmark != benchmark.Benchmark(mockbank.CDI{}) {
			t.Errorf("providersOf[mock] = %+v, want the mock bank, the mock investments and the mock CDI", got)
		}
	})
	t.Run("should read bank accounts and investments of pluggy through one client", func(t *testing.T) {
		got := providersOf["pluggy"](config{provider: "pluggy", pluggyBaseURL: "http://pluggy.invalid"}, nil)
		client, isClient := got.ledger.(*pluggy.Client)
		if !isClient || got.investments != institution.Provider(pluggy.NewInvestments(client)) {
			t.Errorf("providersOf[pluggy] = %+v, want investments over the client of the bank accounts", got)
		}
	})
	t.Run("should compare pluggy to the CDI of the Central Bank, kept in the database", func(t *testing.T) {
		got := providersOf["pluggy"](config{provider: "pluggy", benchmarkBaseURL: "http://bcb.invalid"}, nil)
		if _, isStored := got.benchmark.(*persistence.BenchmarkRates); !isStored || got.benchmark.Name() != "CDI" {
			t.Errorf("providersOf[pluggy].benchmark = %T %v, want the stored CDI", got.benchmark, got.benchmark)
		}
	})
	t.Run("should know every provider that the configuration accepts", func(t *testing.T) {
		for _, provider := range []string{"mock", "pluggy"} {
			if providersOf[provider] == nil {
				t.Errorf("providersOf[%s] is missing", provider)
			}
		}
	})
}

func TestNewPortfolio(t *testing.T) {
	t.Run("should serve a portfolio with any investment provider", func(t *testing.T) {
		if got := newPortfolio(providersOf["mock"](config{}, nil), "off", nil, slog.New(slog.DiscardHandler)); got == nil || got.Measurer == nil {
			t.Error("newPortfolio() = nil, want a portfolio")
		}
	})
	t.Run("should assess and list the performance fee", func(t *testing.T) {
		got := newPortfolio(providersOf["mock"](config{}, nil), "off", nil, slog.New(slog.DiscardHandler))
		if got.FeeAssessor == nil || got.FeeLister == nil {
			t.Errorf("newPortfolio() = %+v, want the use cases of the performance fee", got)
		}
	})
}

func TestNewPortfolioAllocation(t *testing.T) {
	t.Run("should serve no use case of the allocation while it is off", func(t *testing.T) {
		got := newPortfolio(providersOf["mock"](config{}, nil), "off", nil, slog.New(slog.DiscardHandler))
		if got.Allocation != api.AllocationFeature(api.AllocationOff{}) {
			t.Errorf("newPortfolio(off).Allocation = %#v, want AllocationOff", got.Allocation)
		}
	})
	t.Run("should serve the profile and the drift when it is on", func(t *testing.T) {
		got := newPortfolio(providersOf["mock"](config{}, nil), "on", nil, slog.New(slog.DiscardHandler))
		on, isOn := got.Allocation.(api.AllocationOn)
		if !isOn || on.Assessor == nil || on.Reader == nil || on.Measurer == nil {
			t.Errorf("newPortfolio(on).Allocation = %#v, want AllocationOn with its use cases", got.Allocation)
		}
	})
	t.Run("should know every value that the configuration accepts", func(t *testing.T) {
		for _, value := range []string{"off", "on"} {
			if allocationFeatures[value] == nil {
				t.Errorf("allocationFeatures[%s] is missing", value)
			}
		}
	})
}
