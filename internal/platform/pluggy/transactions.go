package pluggy

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// ListTransactions returns every transaction of the account dated from
// dateFrom on, following the cursor to the last page. A zero dateFrom asks
// for the whole history. dateTo is never sent on purpose: a scheduled
// payment arrives PENDING with a future date, and an upper bound would hide
// it.
func (c *Client) ListTransactions(ctx context.Context, accountID string, dateFrom time.Time) ([]Transaction, error) {
	query := url.Values{"accountId": {accountID}}
	if !dateFrom.IsZero() {
		query.Set("dateFrom", dateFrom.Format(time.DateOnly))
	}
	firstPage := "?" + query.Encode()

	var transactions []Transaction
	for next := &firstPage; next != nil; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var page transactionPage
		if err := c.do(ctx, http.MethodGet, "/v2/transactions"+*next, nil, &page); err != nil {
			return nil, err
		}
		transactions = append(transactions, page.Results...)
		next = page.Next
	}
	return transactions, nil
}
