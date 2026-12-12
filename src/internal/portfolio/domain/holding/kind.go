package holding

import (
	"errors"
	"fmt"
)

var (
	ErrKind         = errors.New("classe de ativo inválida")
	ErrMovementKind = errors.New("tipo de movimento inválido")
	ErrStatus       = errors.New("situação da posição inválida")
)

// Kind is the asset class of a holding.
type Kind struct {
	code string
}

var (
	FixedIncome    = Kind{"fixed_income"}
	MutualFund     = Kind{"mutual_fund"}
	Equity         = Kind{"equity"}
	ETF            = Kind{"etf"}
	Pension        = Kind{"pension"}
	StructuredNote = Kind{"structured_note"}
	OtherKind      = Kind{"other"}
)

var kinds = lookup(FixedIncome, MutualFund, Equity, ETF, Pension, StructuredNote, OtherKind)

func ParseKind(code string) (Kind, error) {
	return parse(kinds, code, ErrKind)
}

func (k Kind) Code() string { return k.code }

func (k Kind) String() string { return k.code }

func (k Kind) isKnown() bool {
	_, known := kinds[k.code]
	return known
}

// MovementKind is what a movement did to the holding.
type MovementKind struct {
	code string
}

var (
	Contribution = MovementKind{"contribution"}
	Withdrawal   = MovementKind{"withdrawal"}
	Income       = MovementKind{"income"}
	Tax          = MovementKind{"tax"}
	TransferIn   = MovementKind{"transfer_in"}
	TransferOut  = MovementKind{"transfer_out"}
)

var movementKinds = lookup(Contribution, Withdrawal, Income, Tax, TransferIn, TransferOut)

// flowSigns is the effect of each kind on the flow of money of the portfolio.
// Paid income leaves the holding, so it counts as money out. Tax is a cost that
// lowers the return, not a flow.
var flowSigns = map[MovementKind]int{
	Contribution: 1,
	TransferIn:   1,
	Withdrawal:   -1,
	Income:       -1,
	TransferOut:  -1,
	Tax:          0,
}

func ParseMovementKind(code string) (MovementKind, error) {
	return parse(movementKinds, code, ErrMovementKind)
}

func (k MovementKind) Code() string { return k.code }

func (k MovementKind) String() string { return k.code }

// FlowSign is 1 when the movement brings money into the portfolio, -1 when it
// takes money out and 0 when it is no flow.
func (k MovementKind) FlowSign() int { return flowSigns[k] }

func (k MovementKind) isKnown() bool {
	_, known := movementKinds[k.code]
	return known
}

// Status tells whether the investor still has the holding.
type Status struct {
	code string
}

var (
	Active    = Status{"active"}
	Withdrawn = Status{"withdrawn"}
)

var statuses = lookup(Active, Withdrawn)

func ParseStatus(code string) (Status, error) {
	return parse(statuses, code, ErrStatus)
}

func (s Status) Code() string { return s.code }

type coded interface {
	comparable
	Code() string
}

func lookup[T coded](values ...T) map[string]T {
	table := make(map[string]T, len(values))
	for _, value := range values {
		table[value.Code()] = value
	}
	return table
}

func parse[T coded](table map[string]T, code string, refusal error) (T, error) {
	value, known := table[code]
	if !known {
		var zero T
		return zero, fmt.Errorf("%w: %q", refusal, code)
	}
	return value, nil
}
