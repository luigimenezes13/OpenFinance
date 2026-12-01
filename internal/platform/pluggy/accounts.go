package pluggy

import (
	"context"
	"net/http"
	"net/url"
)

// GetAccount fetches one account by its Pluggy id.
func (c *Client) GetAccount(ctx context.Context, accountID string) (Account, error) {
	var account Account
	if err := c.do(ctx, http.MethodGet, "/accounts/"+url.PathEscape(accountID), nil, &account); err != nil {
		return Account{}, err
	}
	return account, nil
}
