package pluggy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

var errRepeatedCursor = errors.New("pluggy: list transactions: repeated cursor")

// ListTransactions returns every transaction of the account dated from
// dateFrom on, following the cursor to the last page. A zero dateFrom asks
// for the whole history. dateTo is never sent on purpose: a scheduled
// payment arrives PENDING with a future date, and an upper bound would hide
// it. A cursor seen before is an error: following it would never end.
func (c *Client) ListTransactions(ctx context.Context, accountID string, dateFrom time.Time) ([]Transaction, error) {
	query := url.Values{"accountId": {accountID}}
	if !dateFrom.IsZero() {
		query.Set("dateFrom", dateFrom.Format(time.DateOnly))
	}
	firstPage := "?" + query.Encode()

	var transactions []Transaction
	visited := map[string]bool{}
	for next := &firstPage; next != nil; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if visited[*next] {
			return nil, errRepeatedCursor
		}
		visited[*next] = true

		var page transactionPage
		if err := c.do(ctx, http.MethodGet, "/v2/transactions"+*next, nil, &page); err != nil {
			return nil, err
		}
		transactions = append(transactions, page.Results...)
		next = page.Next
	}
	return transactions, nil
}
