package pluggyprovider

import (
	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

func toProviderTransaction(transaction pluggy.Transaction, accountCurrency string) (openfinance.ProviderTransaction, error) {
	// TODO LUIGI: translate one Pluggy transaction into the port (spec §9.2).
	//   - Amount: use *AmountInAccountCurrency with accountCurrency when the
	//     pointer is not nil; otherwise Amount with transaction.CurrencyCode.
	//     Convert it with centsFrom and take the absolute value.
	//   - Direction from Type: "CREDIT" keeps it positive, "DEBIT" makes it
	//     negative, anything else is an error wrapping errUntranslatable.
	//     The sign Pluggy put on the amount is ignored.
	//   - Settlement from Status: "POSTED" is openfinance.SettlementSettled,
	//     "PENDING" is openfinance.SettlementPending, anything else is an
	//     error wrapping errUntranslatable.
	//   - OccurredAt is transaction.Date in UTC, a future date included: the
	//     aggregate decides whether a future date is acceptable.
	//   - ProviderTransactionID and Description pass as they come.
	// Use a switch with a default that returns the error; Go has no
	// fallthrough unless you ask for it.
	// Guided by TestToProviderTransaction in translate_test.go.
	return openfinance.ProviderTransaction{}, nil
}

func toProviderBalance(account pluggy.Account) (openfinance.ProviderBalance, error) {
	// TODO LUIGI: translate the account balance into the port (spec §9.2).
	//   - Balance through centsFrom. A "BANK" account keeps the sign; a
	//     "CREDIT" account carries the open bill as a positive number, so
	//     invert it into a negative debt. Another Type is an error wrapping
	//     errUntranslatable.
	//   - CurrencyCode passes as it comes.
	//   - AsOf is account.UpdatedAt in UTC. A zero time.Time (IsZero) means
	//     Pluggy did not send it, and that is an error wrapping
	//     errUntranslatable: without AsOf the aggregate cannot refuse a stale
	//     balance.
	// Guided by TestToProviderBalance in translate_test.go.
	return openfinance.ProviderBalance{}, nil
}
