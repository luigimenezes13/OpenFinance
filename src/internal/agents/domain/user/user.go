// Package user is the person the agents suggest to, as the agents see her:
// the signed-in user, whose id is the same one the other contexts use for
// her.
package user

import (
	"errors"

	"github.com/google/uuid"
)

var ErrIdentity = errors.New("identificador inválido")

type ID struct {
	value uuid.UUID
}

func NewID(value uuid.UUID) (ID, error) {
	if value == uuid.Nil {
		return ID{}, ErrIdentity
	}
	return ID{value: value}, nil
}

func (id ID) UUID() uuid.UUID { return id.value }

func (id ID) String() string { return id.value.String() }
