// Package ledger keeps the accounts, categories and transactions of each user:
// the rules and the SQL.
package ledger

import (
	"database/sql"
	"errors"
)

// The text of the errors of this package is part of the API.
var (
	ErrForbidden = errors.New("forbidden")
	ErrCurrency  = errors.New("invalid currency")
)

// Currency is an ISO 4217 code. Amounts are in cents of it.
type Currency string

func (c Currency) valid() bool {
	return c == "BRL" || c == "USD"
}

// Store reads and writes the ledger. Every method takes the user first, and
// returns ErrForbidden for something that belongs to another user.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store on db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}
