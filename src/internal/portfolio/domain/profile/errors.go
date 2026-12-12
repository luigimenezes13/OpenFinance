// Package profile is the investor profile: the answers of the investor to a
// questionnaire in the three dimensions of Res. CVM 30, art. 3 (objective,
// financial situation and knowledge), and the risk profile they lead to. It
// only classifies the investor: nothing here recommends, buys or sells.
package profile

import "errors"

var (
	ErrAnswer      = errors.New("resposta do questionário de perfil inválida")
	ErrRiskProfile = errors.New("perfil de risco inválido")
	ErrNotAssessed = errors.New("o investidor ainda não respondeu o questionário de perfil")
	ErrExpired     = errors.New("o perfil de investidor venceu: responda o questionário de novo")
)
