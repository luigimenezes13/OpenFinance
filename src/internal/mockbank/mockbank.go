// Package mockbank is an Open Finance provider with made-up money, for running
// the API without a bank.
package mockbank

import (
	"context"
	"fmt"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

var days = []struct {
	description string
	amount      int64
}{
	{"Mercado Livre", -8990},
	{"Uber", -2350},
	{"Salário", 350000},
	{"iFood", -6780},
	{"Farmácia", -4520},
}

// Bank has the same five transactions for every account, one for each of the
// last five days. The balance is their sum.
type Bank struct{}

func (Bank) Name() string { return "mock" }

func (Bank) Transactions(_ context.Context, providerAccountID string, since time.Time) ([]ledger.ProviderTransaction, error) {
	now := time.Now().UTC()
	var txs []ledger.ProviderTransaction
	for i, d := range days {
		at := now.Add(-time.Duration(i+1) * 24 * time.Hour)
		if at.Before(since) {
			continue
		}
		txs = append(txs, ledger.ProviderTransaction{
			ID:          fmt.Sprintf("%s-tx-%d", providerAccountID, i),
			Amount:      d.amount,
			Currency:    "BRL",
			OccurredAt:  at,
			Description: d.description,
		})
	}
	return txs, nil
}

func (Bank) Balance(context.Context, string) (ledger.ProviderBalance, error) {
	var sum int64
	for _, d := range days {
		sum += d.amount
	}
	return ledger.ProviderBalance{Amount: sum, Currency: "BRL", AsOf: time.Now().UTC()}, nil
}
