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
)

var (
	errRefused     = errors.New("openrouter: refused")
	errEmptyAnswer = errors.New("openrouter: empty answer")
)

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

// textOf reads the first choice. The body of a refusal is never read nor
// repeated: the error names the model and the status only.
func textOf(model string, status int, body []byte) (string, error) {
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return "", fmt.Errorf("%w: %s: status %d", errRefused, model, status)
	}
	var answer chatAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("%w: %s: the answer is not a chat completion", errEmptyAnswer, model)
	}
	return answer.firstText(model)
}

func (a chatAnswer) firstText(model string) (string, error) {
	if len(a.Choices) == 0 {
		return "", fmt.Errorf("%w: %s: no choice", errEmptyAnswer, model)
	}
	text := strings.TrimSpace(a.Choices[0].Message.Content)
	if text == "" {
		return "", fmt.Errorf("%w: %s: blank content", errEmptyAnswer, model)
	}
	return text, nil
}
