package pluggy

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Investments reads the investments of an item through a Client, so they share
// the key of the bank accounts.
type Investments struct {
	client *Client
}

func NewInvestments(client *Client) Investments {
	return Investments{client: client}
}

func (Investments) Name() string { return "pluggy" }

type item struct {
	Connector struct {
		Name string `json:"name"`
	} `json:"connector"`
}

// Institution names the institution after the connector of the item.
func (i Investments) Institution(ctx context.Context, itemReference string) (institution.ReportedInstitution, error) {
	var found item
	if err := i.client.get(ctx, "/items/"+url.PathEscape(itemReference), &found); err != nil {
		return institution.ReportedInstitution{}, investmentError(err)
	}
	return institution.ReportedInstitution{Name: found.Connector.Name}, nil
}

func (i Investments) Holdings(ctx context.Context, itemReference string) ([]institution.ReportedHolding, error) {
	listed, err := allPages[investment](ctx, i.client, "/v2/investments", url.Values{"itemId": {itemReference}})
	if err != nil {
		return nil, investmentError(err)
	}
	reported := make([]institution.ReportedHolding, len(listed))
	for index, found := range listed {
		if reported[index], err = found.report(); err != nil {
			return nil, fmt.Errorf("pluggy: investment %s: %w", found.ID, err)
		}
	}
	return reported, nil
}

// Movements reads the investment too, because only it knows the currency of
// its transactions.
func (i Investments) Movements(ctx context.Context, holdingReference string, since time.Time) ([]institution.ReportedMovement, error) {
	currency, err := i.currencyOf(ctx, holdingReference)
	if err != nil {
		return nil, err
	}
	listed, err := allPages[investmentTransaction](ctx, i.client, "/v2/investments/"+url.PathEscape(holdingReference)+"/transactions", transactionsSince(since))
	if err != nil {
		return nil, investmentError(err)
	}
	return reportMovements(listed, currency)
}

func (i Investments) currencyOf(ctx context.Context, holdingReference string) (shared.Currency, error) {
	var found struct {
		Currency string `json:"currencyCode"`
	}
	if err := i.client.get(ctx, "/investments/"+url.PathEscape(holdingReference), &found); err != nil {
		return shared.Currency{}, investmentError(err)
	}
	currency, err := shared.ParseCurrency(found.Currency)
	if err != nil {
		return shared.Currency{}, fmt.Errorf("pluggy: investment %s: %w", holdingReference, err)
	}
	return currency, nil
}

func transactionsSince(since time.Time) url.Values {
	query := url.Values{}
	if !since.IsZero() {
		query.Set("dateFrom", since.UTC().Format(time.DateOnly))
	}
	return query
}

func reportMovements(listed []investmentTransaction, currency shared.Currency) ([]institution.ReportedMovement, error) {
	var reported []institution.ReportedMovement
	for _, found := range listed {
		movement, carriesMoney, err := found.report(currency)
		if err != nil {
			return nil, fmt.Errorf("pluggy: investment transaction %s: %w", found.ID, err)
		}
		reported = appendWhen(reported, movement, carriesMoney)
	}
	return reported, nil
}

func appendWhen[T any](list []T, value T, wanted bool) []T {
	if !wanted {
		return list
	}
	return append(list, value)
}

// investmentFailures turns a failure of the request into an error of the port,
// in order. A 404 means Pluggy does not know the item or the investment.
var investmentFailures = []struct{ cause, reported error }{
	{errConsent, institution.ErrConsentExpired},
	{errNotFound, institution.ErrItemNotFound},
	{errUnauthorized, institution.ErrProviderUnavailable},
	{errForbidden, institution.ErrProviderUnavailable},
	{errRateLimited, institution.ErrProviderUnavailable},
	{errUnavailable, institution.ErrProviderUnavailable},
}

func investmentError(err error) error {
	for _, failure := range investmentFailures {
		if errors.Is(err, failure.cause) {
			return fmt.Errorf("%w: %v", failure.reported, err)
		}
	}
	return err
}
