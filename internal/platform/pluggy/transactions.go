package pluggy

import (
	"context"
	"time"
)

// ListTransactions returns every transaction of the account dated from
// dateFrom on, following the cursor to the last page. A zero dateFrom asks
// for the whole history. dateTo is never sent on purpose: a scheduled
// payment arrives PENDING with a future date, and an upper bound would hide
// it.
func (c *Client) ListTransactions(ctx context.Context, accountID string, dateFrom time.Time) ([]Transaction, error) {
	// TODO LUIGI: build the first query with url.Values: accountId always,
	// dateFrom as dateFrom.Format(time.DateOnly) only when it is not zero,
	// and never dateTo. Request "/v2/transactions?" + query.Encode() through
	// c.do into a transactionPage and append its Results. While page.Next is
	// not nil, request "/v2/transactions" + *page.Next (Pluggy hands the
	// query string ready) and append again. Before each page, stop and
	// return ctx.Err() if the context is done.
	// Guided by TestListTransactions in transactions_test.go.
	return nil, nil
}
