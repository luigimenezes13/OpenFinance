package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A Provider returns ErrConsentExpired when the user has to connect the bank
// again, and ErrProviderUnavailable when trying later can work.
var (
	ErrNotConnected        = errors.New("openfinance: account is not connected to a provider")
	ErrProviderMismatch    = errors.New("openfinance: account belongs to another provider")
	ErrProviderUnavailable = errors.New("openfinance: provider unavailable")
	ErrConsentExpired      = errors.New("openfinance: consent expired, reconnect required")
	ErrAccountCurrency     = errors.New("account: currency mismatch")
	ErrExternalRef         = errors.New("transaction: invalid external ref")
)

// Provider reads accounts of a bank through Open Finance.
type Provider interface {
	// Name is what Account.Provider has for the accounts of this provider.
	Name() string
	// Transactions returns the transactions since then. A zero since means all.
	Transactions(ctx context.Context, providerAccountID string, since time.Time) ([]ProviderTransaction, error)
	Balance(ctx context.Context, providerAccountID string) (ProviderBalance, error)
}

// ProviderTransaction is a transaction as the provider has it. Amount is
// negative when money goes out. The ID is not stable: the provider can change
// it when the bank corrects the transaction.
type ProviderTransaction struct {
	ID          string
	Amount      int64
	Currency    Currency
	OccurredAt  time.Time
	Description string
	Pending     bool
}

// ProviderBalance is the balance at AsOf. The debt of a credit card is negative.
type ProviderBalance struct {
	Amount   int64
	Currency Currency
	AsOf     time.Time
}

// ImportResult is what an import stored. BalanceApplied is false when the
// account already had a newer balance.
type ImportResult struct {
	Transactions   []Transaction
	Balance        ProviderBalance
	BalanceApplied bool
}

// Import copies settled transactions and the balance from p into the account.
// It stores everything or nothing, and calls p before it opens the database
// transaction. A second import of the same period stores its transactions again.
func (s *Store) Import(ctx context.Context, p Provider, userID, accountID uuid.UUID, since time.Time) (ImportResult, error) {
	a, err := s.Account(ctx, userID, accountID)
	if err != nil {
		return ImportResult{}, err
	}
	if a.Provider == "" {
		return ImportResult{}, ErrNotConnected
	}
	if a.Provider != p.Name() {
		return ImportResult{}, ErrProviderMismatch
	}

	fetched, err := p.Transactions(ctx, a.ProviderAccountID, since)
	if err != nil {
		return ImportResult{}, err
	}
	balance, err := p.Balance(ctx, a.ProviderAccountID)
	if err != nil {
		return ImportResult{}, err
	}
	txs, err := settled(a, fetched)
	if err != nil {
		return ImportResult{}, err
	}
	if balance.Currency != a.Currency {
		return ImportResult{}, ErrAccountCurrency
	}

	applied, err := s.saveImport(ctx, a.ID, txs, balance)
	if err != nil {
		return ImportResult{}, fmt.Errorf("save import: %w", err)
	}
	return ImportResult{Transactions: txs, Balance: balance, BalanceApplied: applied}, nil
}

// settled returns the transactions to store in a. It leaves out the pending
// ones, which can still change, and refuses them all when one is invalid.
func settled(a Account, fetched []ProviderTransaction) ([]Transaction, error) {
	var txs []Transaction
	for _, f := range fetched {
		if f.Pending {
			continue
		}
		if f.Currency != a.Currency {
			return nil, ErrAccountCurrency
		}
		if strings.TrimSpace(f.ID) == "" {
			return nil, ErrExternalRef
		}
		t, err := newTransaction(a, f.Amount, f.OccurredAt, f.Description)
		if err != nil {
			return nil, err
		}
		t.Provider = a.Provider
		t.ProviderTransactionID = f.ID
		txs = append(txs, t)
	}
	return txs, nil
}

// saveImport is the only code that writes a balance. An older balance is ignored.
func (s *Store) saveImport(ctx context.Context, accountID uuid.UUID, txs []Transaction, b ProviderBalance) (applied bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	for _, t := range txs {
		if err := insertTransaction(ctx, tx.ExecContext, t); err != nil {
			return false, err
		}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE accounts SET balance_amount = $2, balance_as_of = $3, updated_at = now()
		WHERE id = $1 AND balance_as_of <= $3`, accountID, b.Amount, b.AsOf)
	if err != nil {
		return false, fmt.Errorf("update balance: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update balance: %w", err)
	}
	return n == 1, tx.Commit()
}
