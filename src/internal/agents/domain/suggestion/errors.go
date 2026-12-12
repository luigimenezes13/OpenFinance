// Package suggestion is an action an agent suggests to a user, waiting for
// her answer. Accepting only records the answer: no action of the list places
// an order, moves money or promises a return, and nothing here executes one.
package suggestion

import "errors"

var (
	ErrIdentity         = errors.New("identificador inválido")
	ErrAgentKey         = errors.New("chave de agente inválida: use letras minúsculas e números separados por hífen")
	ErrNature           = errors.New("natureza de agente desconhecida")
	ErrAction           = errors.New("ação desconhecida")
	ErrRationale        = errors.New("a sugestão precisa de um porquê, e cada ponto conferido de um nome e um valor")
	ErrOrigin           = errors.New("a sugestão precisa do evento que a originou: id, nome e data")
	ErrValidity         = errors.New("a validade da sugestão precisa ser positiva")
	ErrStatus           = errors.New("situação de sugestão desconhecida: use suggested, accepted, declined ou expired")
	ErrAdviceDisabled   = errors.New("sugestão de investimento está desligada: sugerir o que comprar, vender ou como alocar é consultoria (Res. CVM 19)")
	ErrNotFound         = errors.New("sugestão não encontrada")
	ErrAlreadyAnswered  = errors.New("esta sugestão já foi respondida")
	ErrExpired          = errors.New("esta sugestão venceu sem resposta")
	ErrAlreadySuggested = errors.New("o agente já sugeriu a partir deste evento")
	ErrAwaitingAnswer   = errors.New("o agente já tem uma sugestão desta ação esperando a resposta do usuário")
)

// ErrNotRecipient reads as not found on purpose: a user never learns that a
// suggestion to someone else exists.
var ErrNotRecipient = errors.New("sugestão não encontrada")

var repetitions = []error{ErrAlreadySuggested, ErrAwaitingAnswer}

// IsRepetition tells an error that means there is nothing new to suggest:
// the event was already considered, because delivery is at least once, or
// the same action still waits for an answer.
func IsRepetition(err error) bool {
	for _, repetition := range repetitions {
		if errors.Is(err, repetition) {
			return true
		}
	}
	return false
}
