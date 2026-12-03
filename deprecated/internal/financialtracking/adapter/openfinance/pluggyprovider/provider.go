// Package pluggyprovider implements the openfinance.Provider port over the
// Pluggy transport. It is Financial Tracking's side of the anti-corruption
// layer: Pluggy's DEBIT and CREDIT, decimals and statuses stop here.
package pluggyprovider

import (
	"context"
	"time"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

const providerName = "pluggy"

// Provider reads accounts and transactions from Pluggy.
type Provider struct {
	client *pluggy.Client
}

var _ openfinance.Provider = (*Provider)(nil)

// New builds the adapter over a Pluggy client.
func New(client *pluggy.Client) *Provider {
	return &Provider{client: client}
}

// Name is the provider an account Source must name to be imported here.
func (p *Provider) Name() string {
	return providerName
}

// FetchTransactions reads the account first because a purchase in a foreign
// currency is converted into the account's currency, which only the account
// knows.
func (p *Provider) FetchTransactions(ctx context.Context, providerAccountID string, since time.Time) ([]openfinance.ProviderTransaction, error) {
	account, err := p.client.GetAccount(ctx, providerAccountID)
	if err != nil {
		return nil, translateError(err)
	}
	transactions, err := p.client.ListTransactions(ctx, providerAccountID, since)
	if err != nil {
		return nil, translateError(err)
	}
	return toProviderTransactions(transactions, account.CurrencyCode)
}

// FetchBalance reads the current balance of the account.
func (p *Provider) FetchBalance(ctx context.Context, providerAccountID string) (openfinance.ProviderBalance, error) {
	account, err := p.client.GetAccount(ctx, providerAccountID)
	if err != nil {
		return openfinance.ProviderBalance{}, translateError(err)
	}
	return toProviderBalance(account)
}

func toProviderTransactions(transactions []pluggy.Transaction, accountCurrency string) ([]openfinance.ProviderTransaction, error) {
	translated := make([]openfinance.ProviderTransaction, 0, len(transactions))
	for _, transaction := range transactions {
		providerTransaction, err := toProviderTransaction(transaction, accountCurrency)
		if err != nil {
			return nil, err
		}
		translated = append(translated, providerTransaction)
	}
	return translated, nil
}
