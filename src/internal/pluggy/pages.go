package pluggy

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var errRepeatedCursor = errors.New("repeated cursor")

// cursorPage is a page of a listing. Next is the query of the following page,
// and null on the last one.
type cursorPage[T any] struct {
	Results []T    `json:"results"`
	Next    string `json:"next"`
}

// allPages follows the pages of path to the last one, starting with query,
// which may be empty. It stops at a cursor it already followed, which would
// otherwise loop forever.
func allPages[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	var list []T
	followed := map[string]bool{}
	for next := "?" + query.Encode(); next != ""; {
		page, err := followCursor[T](ctx, c, path, next, followed)
		if err != nil {
			return nil, err
		}
		list = append(list, page.Results...)
		next = page.Next
	}
	return list, nil
}

func followCursor[T any](ctx context.Context, c *Client, path, cursor string, followed map[string]bool) (cursorPage[T], error) {
	var page cursorPage[T]
	if followed[cursor] {
		return page, fmt.Errorf("pluggy: list %s: %w", path, errRepeatedCursor)
	}
	followed[cursor] = true
	err := c.get(ctx, path+strings.TrimSuffix(cursor, "?"), &page)
	return page, err
}
