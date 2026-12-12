// Package pluggy reads bank accounts and investments from Pluggy. Its decimals,
// types and statuses do not leave this package.
package pluggy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// keyLifetime is ten minutes less than the two hours that Pluggy gives a key,
// so a request does not leave with a key that is about to expire.
const keyLifetime = 110 * time.Minute

var (
	errUnauthorized = errors.New("pluggy: unauthorized")
	errConsent      = errors.New("pluggy: consent rejected")
	errForbidden    = errors.New("pluggy: forbidden")
	errNotFound     = errors.New("pluggy: not found")
	errRateLimited  = errors.New("pluggy: rate limited")
	errUnavailable  = errors.New("pluggy: unavailable")
)

// Client implements ledger.Provider. It is safe for concurrent use.
type Client struct {
	baseURL      string
	clientID     string
	clientSecret string
	http         *http.Client

	mu        sync.Mutex // held during a login, so requests share one key
	key       string
	expiresAt time.Time
}

// New returns a Client that logs in on the first request.
func New(baseURL, clientID, clientSecret string) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		clientID:     clientID,
		clientSecret: clientSecret,
		http: &http.Client{
			Timeout: 20 * time.Second,
			// A redirect would take the key or the secret to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// get reads path into out. When Pluggy refuses the key, it logs in again and
// repeats the request once.
func (c *Client) get(ctx context.Context, path string, out any) error {
	key, err := c.currentKey(ctx)
	if err != nil {
		return err
	}
	err = c.getWithKey(ctx, key, path, out)
	if !errors.Is(err, errUnauthorized) {
		return err
	}

	c.dropKey(key)
	key, err = c.currentKey(ctx)
	if err != nil {
		return err
	}
	return c.getWithKey(ctx, key, path, out)
}

func (c *Client) getWithKey(ctx context.Context, key, path string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("pluggy: build request: %w", err)
	}
	r.Header.Set("X-API-KEY", key)
	return c.send(r, out)
}

func (c *Client) currentKey(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != "" && time.Now().Before(c.expiresAt) {
		return c.key, nil
	}
	key, err := c.login(ctx)
	if err != nil {
		return "", fmt.Errorf("pluggy: authenticate: %w", err)
	}
	c.key, c.expiresAt = key, time.Now().Add(keyLifetime)
	return key, nil
}

// dropKey forgets a refused key, unless another request already replaced it.
func (c *Client) dropKey(refused string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == refused {
		c.key = ""
	}
}

func (c *Client) login(ctx context.Context) (string, error) {
	body, err := json.Marshal(map[string]string{"clientId": c.clientID, "clientSecret": c.clientSecret})
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/auth", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	var out struct {
		APIKey string `json:"apiKey"`
	}
	err = c.send(r, &out)
	return out.APIKey, err
}

func (c *Client) send(r *http.Request, out any) error {
	r.Header.Set("Accept", "application/json")
	res, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnavailable, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("%w: read response: %w", errUnavailable, err)
	}
	if err := checkStatus(res.StatusCode, body); err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("pluggy: decode response: %w", err)
	}
	return nil
}

func checkStatus(status int, body []byte) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusUnauthorized:
		return errUnauthorized
	case status == http.StatusForbidden:
		return checkForbidden(body)
	case status == http.StatusNotFound:
		return errNotFound
	case status == http.StatusTooManyRequests:
		return errRateLimited
	case status >= 500:
		return fmt.Errorf("%w: status %d", errUnavailable, status)
	}
	return fmt.Errorf("pluggy: unexpected status %d", status)
}

// checkForbidden reads the code of a 403, because Pluggy uses that status for a
// refused key, for a rejected consent and for a blocked IP address.
func checkForbidden(body []byte) error {
	var refusal struct {
		Code string `json:"codeDescription"`
	}
	if err := json.Unmarshal(body, &refusal); err != nil {
		return fmt.Errorf("%w: unreadable body", errForbidden)
	}
	switch refusal.Code {
	case "API_KEY_MISSING_OR_INVALID":
		return errUnauthorized
	case "BALANCE_CONSENT_ERROR":
		return errConsent
	}
	return fmt.Errorf("%w: code %q", errForbidden, refusal.Code)
}
