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
	ErrTransactionID       = errors.New("transaction: invalid id")
	ErrTransactionNotFound = errors.New("transaction: not found")
	ErrZeroAmount          = errors.New("transaction: amount must be non-zero")
	ErrOccurredAt          = errors.New("transaction: invalid occurred at")
	ErrDescription         = errors.New("transaction: invalid description")
	ErrAssignedBy          = errors.New("transaction: invalid category assignment")
	ErrPeriod              = errors.New("transaction: invalid period")
	ErrPage                = errors.New("invalid page")
)

// AssignedBy tells who chose the category of a transaction.
type AssignedBy string

// AssignedByUser is the only AssignedBy that this code chooses by itself.
const AssignedByUser AssignedBy = "user"

func (a AssignedBy) valid() bool {
	return a == AssignedByUser || a == "rule"
}

// Transaction is money that came in, or went out when Amount is negative.
// AssignedBy and AssignedAt are zero without a category. Provider and
// ProviderTransactionID are empty when the user recorded it by hand.
type Transaction struct {
	ID                    uuid.UUID
	UserID                uuid.UUID
	AccountID             uuid.UUID
	Amount                int64
	Currency              Currency
	OccurredAt            time.Time
	Description           string
	Reconciled            bool
	CategoryID            uuid.NullUUID
	AssignedBy            AssignedBy
	AssignedAt            time.Time
	Provider              string
	ProviderTransactionID string
}

// newTransaction returns a transaction of a, in its currency.
func newTransaction(a Account, amount int64, occurredAt time.Time, description string) (Transaction, error) {
	description = strings.TrimSpace(description)
	switch {
	case amount == 0:
		return Transaction{}, ErrZeroAmount
	case description == "":
		return Transaction{}, ErrDescription
	case occurredAt.IsZero() || occurredAt.After(time.Now()):
		return Transaction{}, ErrOccurredAt
	}
	return Transaction{
		ID:          uuid.New(),
		UserID:      a.UserID,
		AccountID:   a.ID,
		Amount:      amount,
		Currency:    a.Currency,
		OccurredAt:  occurredAt,
		Description: description,
	}, nil
}

// insertTransaction writes t with exec, the ExecContext of a database or of an
// open database transaction.
func insertTransaction(ctx context.Context, exec func(context.Context, string, ...any) (sql.Result, error), t Transaction) error {
	_, err := exec(ctx, `
		INSERT INTO transactions (id, user_id, account_id, amount, currency, occurred_at, description,
			external_ref_provider, external_ref_provider_transaction_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		t.ID, t.UserID, t.AccountID, t.Amount, t.Currency, t.OccurredAt, t.Description,
		t.Provider, t.ProviderTransactionID, time.Now())
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}
	return nil
}

// RecordTransaction adds a transaction by hand. It does not change the balance
// of the account.
func (s *Store) RecordTransaction(ctx context.Context, userID, accountID uuid.UUID, amount int64, occurredAt time.Time, description string) (Transaction, error) {
	a, err := s.Account(ctx, userID, accountID)
	if err != nil {
		return Transaction{}, err
	}
	t, err := newTransaction(a, amount, occurredAt, description)
	if err != nil {
		return Transaction{}, err
	}
	if err := insertTransaction(ctx, s.db.ExecContext, t); err != nil {
		return Transaction{}, err
	}
	return t, nil
}

const selectTransaction = `
	SELECT id, user_id, account_id, amount, currency, occurred_at, description, reconciled,
		category_id, category_assigned_by, category_assigned_at,
		external_ref_provider, external_ref_provider_transaction_id
	FROM transactions `

func scanTransaction(scan func(...any) error) (Transaction, error) {
	var t Transaction
	var assignedAt sql.NullTime
	err := scan(&t.ID, &t.UserID, &t.AccountID, &t.Amount, &t.Currency, &t.OccurredAt, &t.Description, &t.Reconciled,
		&t.CategoryID, &t.AssignedBy, &assignedAt,
		&t.Provider, &t.ProviderTransactionID)
	t.AssignedAt = assignedAt.Time
	return t, err
}

// Transaction returns a transaction of the user.
func (s *Store) Transaction(ctx context.Context, userID, id uuid.UUID) (Transaction, error) {
	if id == uuid.Nil {
		return Transaction{}, ErrTransactionID
	}
	t, err := scanTransaction(s.db.QueryRowContext(ctx, selectTransaction+`WHERE id = $1`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrTransactionNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("find transaction: %w", err)
	}
	if t.UserID != userID {
		return Transaction{}, ErrForbidden
	}
	return t, nil
}

// Filter chooses transactions. A field with the zero value does not filter, and
// From and To are part of the period.
type Filter struct {
	AccountID  uuid.NullUUID
	CategoryID uuid.NullUUID
	From       time.Time
	To         time.Time
}

func (f Filter) check() error {
	if f.AccountID.Valid && f.AccountID.UUID == uuid.Nil {
		return ErrAccountID
	}
	if f.CategoryID.Valid && f.CategoryID.UUID == uuid.Nil {
		return ErrCategoryID
	}
	if !f.From.IsZero() && !f.To.IsZero() && f.To.Before(f.From) {
		return ErrPeriod
	}
	return nil
}

// Page is a part of a list. The zero value has the first 50 items.
type Page struct {
	Limit  int
	Offset int
}

// Resolve returns p with its limit filled in. The largest limit is 200.
func (p Page) Resolve() (Page, error) {
	if p.Limit < 0 || p.Limit > 200 || p.Offset < 0 {
		return Page{}, ErrPage
	}
	if p.Limit == 0 {
		p.Limit = 50
	}
	return p, nil
}

// Transactions returns the transactions of the user that f chooses, the newest
// first.
func (s *Store) Transactions(ctx context.Context, userID uuid.UUID, f Filter, p Page) ([]Transaction, error) {
	p, err := p.Resolve()
	if err != nil {
		return nil, err
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectTransaction+`
		WHERE user_id = $1
			AND ($2::uuid IS NULL OR account_id = $2)
			AND ($3::uuid IS NULL OR category_id = $3)
			AND ($4::timestamptz IS NULL OR occurred_at >= $4)
			AND ($5::timestamptz IS NULL OR occurred_at <= $5)
		ORDER BY occurred_at DESC, id DESC
		LIMIT $6 OFFSET $7`,
		userID, f.AccountID, f.CategoryID, nullTime(f.From), nullTime(f.To), p.Limit, p.Offset)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	var txs []Transaction
	for rows.Next() {
		t, err := scanTransaction(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("list transactions: %w", err)
		}
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	return txs, nil
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: !t.IsZero()}
}

// Categorize puts a transaction in a category, in place of the one it has.
func (s *Store) Categorize(ctx context.Context, userID, id, categoryID uuid.UUID, by AssignedBy) (Transaction, error) {
	if id == uuid.Nil {
		return Transaction{}, ErrTransactionID
	}
	if categoryID == uuid.Nil {
		return Transaction{}, ErrCategoryID
	}
	if !by.valid() {
		return Transaction{}, ErrAssignedBy
	}
	t, err := s.Transaction(ctx, userID, id)
	if err != nil {
		return Transaction{}, err
	}
	if _, err := s.category(ctx, userID, categoryID); err != nil {
		return Transaction{}, err
	}

	t.CategoryID = uuid.NullUUID{UUID: categoryID, Valid: true}
	t.AssignedBy = by
	t.AssignedAt = time.Now()
	_, err = s.db.ExecContext(ctx, `
		UPDATE transactions
		SET category_id = $2, category_assigned_by = $3, category_assigned_at = $4, updated_at = $4
		WHERE id = $1`, id, categoryID, by, t.AssignedAt)
	if err != nil {
		return Transaction{}, fmt.Errorf("categorize transaction: %w", err)
	}
	return t, nil
}
