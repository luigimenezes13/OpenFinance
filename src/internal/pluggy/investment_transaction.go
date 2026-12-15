package pluggy

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type investmentTransaction struct {
	ID           string       `json:"id"`
	Type         string       `json:"type"`
	MovementType string       `json:"movementType"`
	Amount       *json.Number `json:"amount"`
	NetAmount    *json.Number `json:"netAmount"`
	Date         time.Time    `json:"date"`
}

// operation is what a type of transaction becomes: its kind of movement, which
// for a transfer depends on the direction, and which of its amounts counts.
type operation struct {
	kind   func(direction string) (holding.MovementKind, error)
	amount func(investmentTransaction) *json.Number
}

var operationsByType = map[string]operation{
	"BUY":          {always(holding.Contribution), grossAmount},
	"SELL":         {always(holding.Withdrawal), amountThatLeft},
	"TAX":          {always(holding.Tax), grossAmount},
	"INTEREST":     {always(holding.Income), amountThatLeft},
	"AMORTIZATION": {always(holding.Income), amountThatLeft},
	"TRANSFER":     {transferDirection, grossAmount},
}

// transfersByDirection reads the direction from the holder's side: CREDIT is
// money that came into the position, DEBIT money that left it. Pluggy defaults
// a transfer without a direction to DEBIT, and so does this table.
var transfersByDirection = map[string]holding.MovementKind{
	"CREDIT": holding.TransferIn,
	"DEBIT":  holding.TransferOut,
	"":       holding.TransferOut,
}

func always(kind holding.MovementKind) func(string) (holding.MovementKind, error) {
	return func(string) (holding.MovementKind, error) { return kind, nil }
}

func transferDirection(direction string) (holding.MovementKind, error) {
	kind, known := transfersByDirection[direction]
	if !known {
		return holding.MovementKind{}, fmt.Errorf("unknown movement type %q", direction)
	}
	return kind, nil
}

// yieldTypes are the types whose money can stay in the position. Credited
// there, it is no movement: the gain shows in the next snapshot, and counting it
// as paid income would take it out of the return twice.
var yieldTypes = map[string]bool{"INTEREST": true, "AMORTIZATION": true}

func (t investmentTransaction) staysInPosition() bool {
	return yieldTypes[t.Type] && t.MovementType == "CREDIT"
}

func grossAmount(t investmentTransaction) *json.Number { return t.Amount }

// amountThatLeft prefers the net amount for money that leaves the position.
// The return compares the flows with the net value of the position, which
// already has the taxes of a redemption taken out, so a gross withdrawal would
// show those taxes as a gain on the day of the redemption. Without a net
// amount, the gross is the best Pluggy has.
func amountThatLeft(t investmentTransaction) *json.Number {
	if t.NetAmount == nil {
		return t.Amount
	}
	return t.NetAmount
}

// report returns false for a transaction that is no movement of money: one
// without an amount, like a transfer of quotas, which the holding would refuse,
// and a yield that stays in the position.
func (t investmentTransaction) report(currency shared.Currency) (institution.ReportedMovement, bool, error) {
	operation, known := operationsByType[t.Type]
	if !known {
		return institution.ReportedMovement{}, false, fmt.Errorf("unknown type %q", t.Type)
	}
	if t.staysInPosition() {
		return institution.ReportedMovement{}, false, nil
	}
	kind, err := operation.kind(t.MovementType)
	if err != nil {
		return institution.ReportedMovement{}, false, err
	}
	amount, err := optionalCents(operation.amount(t), 0)
	if err != nil {
		return institution.ReportedMovement{}, false, err
	}
	money, err := shared.NewMoney(max(amount, -amount), currency)
	if err != nil {
		return institution.ReportedMovement{}, false, err
	}
	return institution.ReportedMovement{Reference: t.ID, Kind: kind, Amount: money, OccurredAt: t.Date.UTC()}, money.IsPositive(), nil
}
