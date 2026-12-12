// Package fee calculates the performance fee of a portfolio, semester by
// semester, in the mould of Res. CVM 175, Anexo I, art. 28. It only
// calculates: nothing here charges, bills or moves money.
package fee

import "errors"

var (
	ErrSemester              = errors.New("semestre inválido: use o formato 2026-H1 ou 2026-H2")
	ErrBenchmarkShare        = errors.New("o percentual do índice de referência não pode ficar abaixo de 100%")
	ErrFeeRate               = errors.New("a alíquota da taxa precisa ficar entre 0% e 100%")
	ErrHighWaterMark         = errors.New("linha d'água inválida: o índice precisa ser positivo")
	ErrChargingPolicy        = errors.New("política de cobrança desconhecida")
	ErrSemesterOpen          = errors.New("o semestre ainda não terminou: só se apura um semestre fechado")
	ErrBenchmarkNotPublished = errors.New("o índice de referência ainda não publicou a taxa de um dia depois do fim do semestre: a apuração espera a publicação")
	ErrSemesterNotTracked    = errors.New("a carteira não tinha posição em reais sincronizada até o fim do semestre")
	ErrAlreadyAssessed       = errors.New("este semestre já foi apurado")
	ErrNoAssessment          = errors.New("o investidor ainda não tem apuração")
)
