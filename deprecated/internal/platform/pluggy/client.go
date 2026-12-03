// Package pluggy is the HTTP transport to the Pluggy API: authentication,
// the apiKey cache, pagination and error classification. It holds no
// business rule and imports no bounded context; each context translates the
// wire types into its own language.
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
	"time"
)

const defaultTimeout = 20 * time.Second

// Config holds what the client needs to reach Pluggy. A zero Timeout falls
// back to a finite default: the zero http.Client never times out.
type Config struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
	Timeout      time.Duration
}

// Client talks to the Pluggy API. It is safe for concurrent use.
type Client struct {
	baseURL      string
	clientID     string
	clientSecret string
	httpClient   *http.Client
	apiKeys      *apiKeySource
}

// New builds a client that authenticates lazily, on the first request.
func New(config Config) *Client {
	client := &Client{
		baseURL:      strings.TrimRight(config.BaseURL, "/"),
		clientID:     config.ClientID,
		clientSecret: config.ClientSecret,
		httpClient:   &http.Client{Timeout: timeoutOf(config), CheckRedirect: refuseRedirect},
	}
	client.apiKeys = &apiKeySource{fetch: client.requestAPIKey}
	return client
}

// refuseRedirect keeps the credentials on the configured host: by default the
// http.Client would repeat the X-API-KEY header, and on a 307 the login body
// too, to whatever host the answer names.
func refuseRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func timeoutOf(config Config) time.Duration {
	if config.Timeout > 0 {
		return config.Timeout
	}
	return defaultTimeout
}

// do sends an authenticated request and decodes the answer into out. A 401,
// or a 403 about the key, means the cached apiKey died before its time, so the
// key is renewed and the request repeated exactly once; a second refusal is
// returned as is. A refused login is returned right away, since repeating it
// with the same credentials would not help.
func (c *Client) do(ctx context.Context, method string, path string, body any, out any) error {
	apiKey, err := c.apiKeys.current(ctx)
	if err != nil {
		return err
	}
	err = c.send(ctx, apiKey, method, path, body, out)
	if !errors.Is(err, ErrUnauthorized) {
		return err
	}

	c.apiKeys.invalidate(apiKey)
	renewedKey, err := c.apiKeys.current(ctx)
	if err != nil {
		return err
	}
	return c.send(ctx, renewedKey, method, path, body, out)
}

func (c *Client) send(ctx context.Context, apiKey string, method string, path string, body any, out any) error {
	request, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	request.Header.Set("X-API-KEY", apiKey)
	return c.exchange(request, out)
}

func (c *Client) requestAPIKey(ctx context.Context) (string, error) {
	request, err := c.newRequest(ctx, http.MethodPost, "/auth", authRequest{ClientID: c.clientID, ClientSecret: c.clientSecret})
	if err != nil {
		return "", err
	}
	var response authResponse
	if err := c.exchange(request, &response); err != nil {
		return "", fmt.Errorf("pluggy: authenticate: %w", err)
	}
	return response.APIKey, nil
}

func (c *Client) newRequest(ctx context.Context, method string, path string, body any) (*http.Request, error) {
	payload, err := encode(body)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, payload)
	if err != nil {
		return nil, fmt.Errorf("pluggy: build request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	return request, nil
}

func (c *Client) exchange(request *http.Request, out any) error {
	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusForbidden {
		return refusalFrom(response.Body)
	}
	if err := classifyStatus(response.StatusCode); err != nil {
		return err
	}
	return decode(response.Body, out)
}

func refusalFrom(body io.Reader) error {
	raw, err := read(body)
	if err != nil {
		return err
	}
	return classifyForbidden(raw)
}

// read drains the body before anyone parses it, because the network can still
// fail after the headers arrived, and that is Pluggy being unavailable, not a
// malformed answer.
func read(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %w", ErrUnavailable, err)
	}
	return raw, nil
}

func encode(body any) (io.Reader, error) {
	if body == nil {
		return http.NoBody, nil
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("pluggy: encode request: %w", err)
	}
	return bytes.NewReader(raw), nil
}

func decode(body io.Reader, out any) error {
	raw, err := read(body)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("pluggy: decode response: %w", err)
	}
	return nil
}
