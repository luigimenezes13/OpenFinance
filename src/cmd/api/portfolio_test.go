package main

import (
	"log/slog"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/pluggy"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
)

func TestProvidersOf(t *testing.T) {
	t.Run("should read the mock bank and the mock investments with the mock provider", func(t *testing.T) {
		got := providersOf["mock"](config{provider: "mock"})
		if got.ledger != ledger.Provider(mockbank.Bank{}) || got.investments != institution.Provider(mockbank.Investments{}) {
			t.Errorf("providersOf[mock] = %+v, want the mock bank and the mock investments", got)
		}
	})
	t.Run("should read bank accounts and investments of pluggy through one client", func(t *testing.T) {
		got := providersOf["pluggy"](config{provider: "pluggy", pluggyBaseURL: "http://pluggy.invalid"})
		client, isClient := got.ledger.(*pluggy.Client)
		if !isClient || got.investments != institution.Provider(pluggy.NewInvestments(client)) {
			t.Errorf("providersOf[pluggy] = %+v, want investments over the client of the bank accounts", got)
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
		if got := newPortfolio(mockbank.Investments{}, nil, slog.New(slog.DiscardHandler)); got == nil {
			t.Error("newPortfolio() = nil, want a portfolio")
		}
	})
}
