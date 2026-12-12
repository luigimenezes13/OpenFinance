package holding

import (
	"errors"
	"fmt"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var ErrNegativePosition = errors.New("o valor da posição não pode ser negativo")

// PositionSnapshot is the value of a holding on a day. Net is what counts for
// the return, because the return is measured after income tax and IOF.
type PositionSnapshot struct {
	asOf  shared.Date
	gross shared.Money
	net   shared.Money
	taxes shared.Money
}

func NewPositionSnapshot(asOf shared.Date, gross, net, taxes shared.Money) (PositionSnapshot, error) {
	if !net.IsIn(gross.Currency()) || !taxes.IsIn(gross.Currency()) {
		return PositionSnapshot{}, shared.ErrCurrencyMismatch
	}
	if gross.IsNegative() || net.IsNegative() || taxes.IsNegative() {
		return PositionSnapshot{}, ErrNegativePosition
	}
	return PositionSnapshot{asOf: asOf, gross: gross, net: net, taxes: taxes}, nil
}

func emptyPosition(asOf shared.Date, currency shared.Currency) PositionSnapshot {
	zero := shared.ZeroMoney(currency)
	return PositionSnapshot{asOf: asOf, gross: zero, net: zero, taxes: zero}
}

func (s PositionSnapshot) AsOf() shared.Date { return s.asOf }

func (s PositionSnapshot) Gross() shared.Money { return s.gross }

func (s PositionSnapshot) Net() shared.Money { return s.net }

func (s PositionSnapshot) Taxes() shared.Money { return s.taxes }

func (s PositionSnapshot) Currency() shared.Currency { return s.gross.Currency() }

func (s PositionSnapshot) equals(other PositionSnapshot) bool {
	return s.asOf.Equal(other.asOf) && s.gross == other.gross && s.net == other.net && s.taxes == other.taxes
}

func (s PositionSnapshot) String() string {
	return fmt.Sprintf("%s net %s", s.asOf, s.net)
}
