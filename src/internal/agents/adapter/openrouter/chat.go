package openrouter

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

const (
	maxTokens = 300

	temperature json.Number = "0.2"

	systemPrompt = "Você escreve uma ou duas frases curtas para um aplicativo de finanças pessoais, " +
		"relatando os fatos informados. Use apenas os números informados, escritos exatamente como aparecem. " +
		"Não aconselhe comprar, vender, investir, resgatar, aplicar nem mudar nada. " +
		"Não cite produtos, instituições nem pessoas. Não cumprimente. " +
		"Responda só com o texto, em um único parágrafo."

	absent = "absent"
)

var (
	errRefused     = errors.New("openrouter: refused")
	errRateLimited = fmt.Errorf("%w: rate limited", errRefused)
	errEmptyAnswer = errors.New("openrouter: empty answer")
)

// refusals are the statuses with a meaning of their own. Only the rate limit
// of the free model lets the fallback model be asked.
var refusals = map[int]error{
	http.StatusTooManyRequests: errRateLimited,
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string      `json:"model"`
	Messages    []message   `json:"messages"`
	MaxTokens   int         `json:"max_tokens"`
	Temperature json.Number `json:"temperature"`
}

type chatAnswer struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Usage usage `json:"usage"`
}

// usage is what the API says a call cost, kept as the API wrote it.
type usage struct {
	PromptTokens     json.Number `json:"prompt_tokens"`
	CompletionTokens json.Number `json:"completion_tokens"`
	Cost             json.Number `json:"cost"`
}

type reply struct {
	text  string
	usage usage
}

// messagesFor tells the model the checked points and nothing else.
func messagesFor(points suggestion.CheckedPoints) []message {
	var user strings.Builder
	user.WriteString("Pontos conferidos:")
	points.Each(func(point suggestion.CheckedPoint) {
		fmt.Fprintf(&user, "\n- %s: %s", point.Label(), point.Value())
	})
	return []message{{Role: "system", Content: systemPrompt}, {Role: "user", Content: user.String()}}
}

func chatRequestFor(model string, messages []message) chatRequest {
	return chatRequest{Model: model, Messages: messages, MaxTokens: maxTokens, Temperature: temperature}
}

// replyOf reads the first choice. The body of a refusal is never read nor
// repeated: the error names the model and the status only.
func replyOf(model string, status int, body []byte) (reply, error) {
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return reply{}, fmt.Errorf("%w: %s: status %d", refusalOf(status), model, status)
	}
	var answer chatAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return reply{}, fmt.Errorf("%w: %s: the answer is not a chat completion", errEmptyAnswer, model)
	}
	return answer.firstReply(model)
}

func refusalOf(status int) error {
	refusal, known := refusals[status]
	if !known {
		return errRefused
	}
	return refusal
}

func (a chatAnswer) firstReply(model string) (reply, error) {
	if len(a.Choices) == 0 {
		return reply{}, fmt.Errorf("%w: %s: no choice", errEmptyAnswer, model)
	}
	text := strings.TrimSpace(a.Choices[0].Message.Content)
	if text == "" {
		return reply{}, fmt.Errorf("%w: %s: blank content", errEmptyAnswer, model)
	}
	return reply{text: text, usage: a.Usage}, nil
}

func reported(value json.Number) string {
	if value == "" {
		return absent
	}
	return value.String()
}
