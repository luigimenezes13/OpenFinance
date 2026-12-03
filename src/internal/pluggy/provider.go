package pluggy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

type account struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Balance   json.Number     `json:"balance"`
	Currency  ledger.Currency `json:"currencyCode"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type transaction struct {
	ID          string          `json:"id"`
	Description string          `json:"description"`
	Currency    ledger.Currency `json:"currencyCode"`
	Amount      json.Number     `json:"amount"`
	// AmountInAccountCurrency comes only with a purchase in another currency.
	AmountInAccountCurrency *json.Number `json:"amountInAccountCurrency"`
	Date                    time.Time    `json:"date"`
	Type                    string       `json:"type"`
	Status                  string       `json:"status"`
}

func (c *Client) Name() string { return "pluggy" }

// Transactions reads the account too, because only it knows the currency of
// AmountInAccountCurrency.
func (c *Client) Transactions(ctx context.Context, accountID string, since time.Time) ([]ledger.ProviderTransaction, error) {
	a, err := c.account(ctx, accountID)
	if err != nil {
		return nil, providerError(err)
	}
	list, err := c.transactions(ctx, accountID, since)
	if err != nil {
		return nil, providerError(err)
	}
	txs := make([]ledger.ProviderTransaction, len(list))
	for i, t := range list {
		if txs[i], err = t.translate(a.Currency); err != nil {
			return nil, fmt.Errorf("pluggy: transaction %s: %w", t.ID, err)
		}
	}
	return txs, nil
}

func (c *Client) Balance(ctx context.Context, accountID string) (ledger.ProviderBalance, error) {
	a, err := c.account(ctx, accountID)
	if err != nil {
		return ledger.ProviderBalance{}, providerError(err)
	}
	b, err := a.translate()
	if err != nil {
		return ledger.ProviderBalance{}, fmt.Errorf("pluggy: account %s: %w", a.ID, err)
	}
	return b, nil
}

func (c *Client) account(ctx context.Context, id string) (account, error) {
	var a account
	err := c.get(ctx, "/accounts/"+url.PathEscape(id), &a)
	return a, err
}

// transactions follows the pages to the last one. It never sends dateTo, which
// would hide a payment scheduled for the future.
func (c *Client) transactions(ctx context.Context, accountID string, since time.Time) ([]transaction, error) {
	q := url.Values{"accountId": {accountID}}
	if !since.IsZero() {
		q.Set("dateFrom", since.Format(time.DateOnly))
	}

	var list []transaction
	seen := map[string]bool{}
	for next := "?" + q.Encode(); next != ""; {
		if seen[next] {
			return nil, errors.New("pluggy: list transactions: repeated cursor")
		}
		seen[next] = true

		var page struct {
			Results []transaction `json:"results"`
			Next    string        `json:"next"` // null on the last page
		}
		if err := c.get(ctx, "/v2/transactions"+next, &page); err != nil {
			return nil, err
		}
		list = append(list, page.Results...)
		next = page.Next
	}
	return list, nil
}

// providerError turns a failure of the request into an error of ledger. The
// rest, like a body that is not JSON, stays as it is.
func providerError(err error) error {
	if errors.Is(err, errConsent) {
		return fmt.Errorf("%w: %v", ledger.ErrConsentExpired, err)
	}
	for _, e := range []error{errUnauthorized, errForbidden, errNotFound, errRateLimited, errUnavailable} {
		if errors.Is(err, e) {
			return fmt.Errorf("%w: %v", ledger.ErrProviderUnavailable, err)
		}
	}
	return err
}

// translate takes the direction from the type. The sign of the amount changes
// between bank accounts and cards.
func (t transaction) translate(accountCurrency ledger.Currency) (ledger.ProviderTransaction, error) {
	amount, currency := t.Amount, t.Currency
	if t.AmountInAccountCurrency != nil {
		amount, currency = *t.AmountInAccountCurrency, accountCurrency
	}
	n, err := cents(amount)
	if err != nil {
		return ledger.ProviderTransaction{}, err
	}
	n = max(n, -n)
	switch t.Type {
	case "CREDIT":
	case "DEBIT":
		n = -n
	default:
		return ledger.ProviderTransaction{}, fmt.Errorf("unknown type %q", t.Type)
	}
	if t.Status != "POSTED" && t.Status != "PENDING" {
		return ledger.ProviderTransaction{}, fmt.Errorf("unknown status %q", t.Status)
	}
	return ledger.ProviderTransaction{
		ID:          t.ID,
		Amount:      n,
		Currency:    currency,
		OccurredAt:  t.Date.UTC(),
		Description: t.Description,
		Pending:     t.Status == "PENDING",
	}, nil
}

// translate inverts the balance of a card. Pluggy has the open bill as a
// positive number, and for the user it is a debt.
func (a account) translate() (ledger.ProviderBalance, error) {
	if a.UpdatedAt.IsZero() {
		return ledger.ProviderBalance{}, errors.New("balance without updatedAt")
	}
	n, err := cents(a.Balance)
	if err != nil {
		return ledger.ProviderBalance{}, err
	}
	switch a.Type {
	case "BANK":
	case "CREDIT":
		n = -n
	default:
		return ledger.ProviderBalance{}, fmt.Errorf("unknown type %q", a.Type)
	}
	return ledger.ProviderBalance{Amount: n, Currency: a.Currency, AsOf: a.UpdatedAt.UTC()}, nil
}
