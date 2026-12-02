package pluggyprovider

import (
	"encoding/json"
	"fmt"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func toProviderTransaction(transaction pluggy.Transaction, accountCurrency string) (openfinance.ProviderTransaction, error) {
	amount, currencyCode := chargedAmount(transaction, accountCurrency)
	cents, err := centsFrom(amount)
	if err != nil {
		return openfinance.ProviderTransaction{}, fmt.Errorf("transaction %s: %w", transaction.ID, err)
	}
	directedCents, err := directedByType(transaction.Type, cents)
	if err != nil {
		return openfinance.ProviderTransaction{}, fmt.Errorf("transaction %s: %w", transaction.ID, err)
	}
	settlement, err := settlementFrom(transaction.Status)
	if err != nil {
		return openfinance.ProviderTransaction{}, fmt.Errorf("transaction %s: %w", transaction.ID, err)
	}

	return openfinance.ProviderTransaction{
		ProviderTransactionID: transaction.ID,
		AmountInCents:         directedCents,
		CurrencyCode:          currencyCode,
		Description:           transaction.Description,
		OccurredAt:            transaction.Date.UTC(),
		Settlement:            settlement,
	}, nil
}

func toProviderBalance(account pluggy.Account) (openfinance.ProviderBalance, error) {
	if account.UpdatedAt.IsZero() {
		return openfinance.ProviderBalance{}, fmt.Errorf("account %s without updatedAt: %w", account.ID, errUntranslatable)
	}
	cents, err := centsFrom(account.Balance)
	if err != nil {
		return openfinance.ProviderBalance{}, fmt.Errorf("account %s: %w", account.ID, err)
	}
	ownedCents, err := ownedByAccountType(account.Type, cents)
	if err != nil {
		return openfinance.ProviderBalance{}, fmt.Errorf("account %s: %w", account.ID, err)
	}

	return openfinance.ProviderBalance{
		AmountInCents: ownedCents,
		CurrencyCode:  account.CurrencyCode,
		AsOf:          account.UpdatedAt.UTC(),
	}, nil
}

// chargedAmount prefers the amount already converted into the account's
// currency, which Pluggy only sends for a purchase in a foreign one.
func chargedAmount(transaction pluggy.Transaction, accountCurrency string) (json.Number, string) {
	if transaction.AmountInAccountCurrency != nil {
		return *transaction.AmountInAccountCurrency, accountCurrency
	}
	return transaction.Amount, transaction.CurrencyCode
}

// directedByType ignores the sign Pluggy put on the amount: it varies between
// bank accounts and cards, while the type always tells the direction.
func directedByType(transactionType string, cents int64) (int64, error) {
	magnitude := max(cents, -cents)
	switch transactionType {
	case "CREDIT":
		return magnitude, nil
	case "DEBIT":
		return -magnitude, nil
	default:
		return 0, fmt.Errorf("transaction type %q: %w", transactionType, errUntranslatable)
	}
}

func settlementFrom(status string) (string, error) {
	switch status {
	case "POSTED":
		return openfinance.SettlementSettled, nil
	case "PENDING":
		return openfinance.SettlementPending, nil
	default:
		return "", fmt.Errorf("transaction status %q: %w", status, errUntranslatable)
	}
}

// ownedByAccountType inverts a card balance: Pluggy reports the open bill as a
// positive number, and for the owner it is a debt.
func ownedByAccountType(accountType string, cents int64) (int64, error) {
	switch accountType {
	case "BANK":
		return cents, nil
	case "CREDIT":
		return -cents, nil
	default:
		return 0, fmt.Errorf("account type %q: %w", accountType, errUntranslatable)
	}
}
