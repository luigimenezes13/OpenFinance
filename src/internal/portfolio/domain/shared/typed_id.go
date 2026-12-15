package shared

import (
	"errors"

	"github.com/google/uuid"
)

var ErrIdentity = errors.New("identificador inválido")

// TypedID is a uuid that only identifies a T, so the id of one aggregate never
// goes where the id of another is expected.
type TypedID[T any] struct {
	value uuid.UUID
}

func NewTypedID[T any](value uuid.UUID) (TypedID[T], error) {
	if value == uuid.Nil {
		return TypedID[T]{}, ErrIdentity
	}
	return TypedID[T]{value: value}, nil
}

func (id TypedID[T]) UUID() uuid.UUID { return id.value }

func (id TypedID[T]) String() string { return id.value.String() }

// Investor marks the ids of investors. The investor is the signed-in user, seen
// by this context.
type Investor struct{}

type InvestorID = TypedID[Investor]

func NewInvestorID(value uuid.UUID) (InvestorID, error) {
	return NewTypedID[Investor](value)
}
