package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrAccountID       = errors.New("account: invalid id")
	ErrAccountName     = errors.New("account: invalid name")
	ErrAccountKind     = errors.New("account: invalid kind")
	ErrAccountNotFound = errors.New("account: not found")
)

// Kind tells what an account is for.
type Kind string

func (k Kind) valid() bool {
	return k == "checking" || k == "savings" || k == "credit_card"
}

// Account holds money in one currency. Provider and ProviderAccountID are
// empty in an account that is not connected to Open Finance.
type Account struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	Name              string
	Kind              Kind
	Balance           int64
	Currency          Currency
	BalanceAsOf       time.Time
	Provider          string
	ProviderAccountID string
}

// CreateAccount opens a manual account with a zero balance.
func (s *Store) CreateAccount(ctx context.Context, userID uuid.UUID, name string, kind Kind, currency Currency) (Account, error) {
	if !kind.valid() {
		return Account{}, ErrAccountKind
	}
	if !currency.valid() {
		return Account{}, ErrCurrency
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Account{}, ErrAccountName
	}

	now := time.Now()
	a := Account{ID: uuid.New(), UserID: userID, Name: name, Kind: kind, Currency: currency, BalanceAsOf: now}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (id, user_id, name, kind, balance_amount, balance_currency, balance_as_of, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 0, $5, $6, $6, $6)`,
		a.ID, a.UserID, a.Name, a.Kind, a.Currency, now)
	if err != nil {
		return Account{}, fmt.Errorf("insert account: %w", err)
	}
	return a, nil
}

const selectAccount = `
	SELECT id, user_id, name, kind, balance_amount, balance_currency, balance_as_of, source_provider, source_provider_account_id
	FROM accounts `

func scanAccount(scan func(...any) error) (Account, error) {
	var a Account
	err := scan(&a.ID, &a.UserID, &a.Name, &a.Kind, &a.Balance, &a.Currency, &a.BalanceAsOf, &a.Provider, &a.ProviderAccountID)
	return a, err
}

// Account returns an account of the user.
func (s *Store) Account(ctx context.Context, userID, id uuid.UUID) (Account, error) {
	if id == uuid.Nil {
		return Account{}, ErrAccountID
	}
	a, err := scanAccount(s.db.QueryRowContext(ctx, selectAccount+`WHERE id = $1`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("find account: %w", err)
	}
	if a.UserID != userID {
		return Account{}, ErrForbidden
	}
	return a, nil
}

// Accounts returns the accounts of the user by name.
func (s *Store) Accounts(ctx context.Context, userID uuid.UUID) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, selectAccount+`WHERE user_id = $1 ORDER BY name`, userID)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	var accounts []Account
	for rows.Next() {
		a, err := scanAccount(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return accounts, nil
}

// RenameAccount changes the name only, so it does not undo the balance of an
// import that runs at the same time.
func (s *Store) RenameAccount(ctx context.Context, userID, id uuid.UUID, name string) (Account, error) {
	a, err := s.Account(ctx, userID, id)
	if err != nil {
		return Account{}, err
	}
	a.Name = strings.TrimSpace(name)
	if a.Name == "" {
		return Account{}, ErrAccountName
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE accounts SET name = $2, updated_at = now() WHERE id = $1`, id, a.Name); err != nil {
		return Account{}, fmt.Errorf("rename account: %w", err)
	}
	return a, nil
}
