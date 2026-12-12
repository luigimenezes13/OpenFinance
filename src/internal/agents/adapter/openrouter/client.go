// Package openrouter words the proposals of the agents through the chat
// completions of OpenRouter, in the format of OpenAI. It sends only the
// checked points, and its key never leaves the Authorization header.
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

const (
	CallTimeout     = 15 * time.Second
	completionsPath = "/chat/completions"
	answerLimit     = 1 << 20
)

// Settings are where OpenRouter is, the key and the two models to ask.
type Settings struct {
	BaseURL       string
	Key           string
	Model         string
	FallbackModel string
}

// Client implements agent.Wording. It is safe for concurrent use.
type Client struct {
	settings Settings
	budget   *CallBudget
	log      *slog.Logger
	http     *http.Client
}

var _ agent.Wording = (*Client)(nil)

func New(settings Settings, budget *CallBudget, log *slog.Logger) *Client {
	settings.BaseURL = strings.TrimRight(settings.BaseURL, "/")
	return &Client{
		settings: settings,
		budget:   budget,
		log:      log,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Word asks the model and, only when it is rate limited, the fallback model
// once: any other failure of the model is returned, so a paid fallback is
// never spent on an error it would repeat. Each attempt spends one call of
// the budget and lasts at most CallTimeout. The author and the action are not
// sent: the model reads the checked points only.
func (c *Client) Word(ctx context.Context, _ suggestion.AgentKey, _ suggestion.Action, points suggestion.CheckedPoints) (string, error) {
	messages := messagesFor(points)
	text, err := c.ask(ctx, c.settings.Model, messages)
	if !errors.Is(err, errRateLimited) {
		return text, err
	}
	text, fallbackErr := c.ask(ctx, c.settings.FallbackModel, messages)
	if fallbackErr != nil {
		return "", errors.Join(err, fallbackErr)
	}
	return text, nil
}

func (c *Client) ask(ctx context.Context, model string, messages []message) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := c.budget.spend(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	request, err := c.requestFor(ctx, chatRequestFor(model, messages))
	if err != nil {
		return "", err
	}
	status, body, err := c.send(request)
	if err != nil {
		return "", fmt.Errorf("openrouter: %s: %w", model, err)
	}
	answered, err := replyOf(model, status, body)
	if err != nil {
		return "", err
	}
	c.logCost(ctx, model, answered.usage)
	return answered.text, nil
}

// logCost writes what the API says the call cost, as it wrote it. Never the
// key, the prompt or the answer.
func (c *Client) logCost(ctx context.Context, model string, spent usage) {
	c.log.InfoContext(ctx, "agents: openrouter call cost",
		"model", model,
		"prompt_tokens", reported(spent.PromptTokens),
		"completion_tokens", reported(spent.CompletionTokens),
		"cost", reported(spent.Cost),
	)
}

func (c *Client) requestFor(ctx context.Context, chat chatRequest) (*http.Request, error) {
	body, err := json.Marshal(chat)
	if err != nil {
		return nil, fmt.Errorf("openrouter: encode request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.settings.BaseURL+completionsPath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openrouter: build request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.settings.Key)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	return request, nil
}

func (c *Client) send(request *http.Request) (int, []byte, error) {
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, answerLimit))
	return response.StatusCode, body, err
}
