package pluggy

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type investment struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Code     string       `json:"code"`
	ISIN     string       `json:"isin"`
	Type     string       `json:"type"`
	Currency string       `json:"currencyCode"`
	Balance  json.Number  `json:"balance"`
	Amount   *json.Number `json:"amount"`
	Taxes    *json.Number `json:"taxes"`
	Taxes2   *json.Number `json:"taxes2"`
	Date     time.Time    `json:"date"`
	Status   string       `json:"status"`
}

var kindsByType = map[string]holding.Kind{
	"COE":          holding.StructuredNote,
	"EQUITY":       holding.Equity,
	"ETF":          holding.ETF,
	"FIXED_INCOME": holding.FixedIncome,
	"MUTUAL_FUND":  holding.MutualFund,
	"SECURITY":     holding.Pension,
	"OTHER":        holding.OtherKind,
}

// statusesByCode reads a missing status as still held: Pluggy leaves it null
// for a connector that does not report it, and a withdrawn position always
// comes as TOTAL_WITHDRAWAL. PENDING is a subscription not settled yet, which
// the investor holds already.
var statusesByCode = map[string]institution.ReportedStatus{
	"":                 institution.StillHeld,
	"ACTIVE":           institution.StillHeld,
	"PENDING":          institution.StillHeld,
	"TOTAL_WITHDRAWAL": institution.WithdrawnInFull,
}

func (i investment) report() (institution.ReportedHolding, error) {
	kind, known := kindsByType[i.Type]
	if !known {
		return institution.ReportedHolding{}, fmt.Errorf("unknown type %q", i.Type)
	}
	status, known := statusesByCode[i.Status]
	if !known {
		return institution.ReportedHolding{}, fmt.Errorf("unknown status %q", i.Status)
	}
	if i.Date.IsZero() {
		return institution.ReportedHolding{}, errors.New("investment without date")
	}
	position, err := i.position()
	if err != nil {
		return institution.ReportedHolding{}, err
	}
	return institution.ReportedHolding{
		Reference: i.ID,
		Name:      i.displayName(),
		Kind:      kind,
		Currency:  position.net.Currency(),
		Status:    status,
		AsOf:      i.Date.UTC(),
		Gross:     position.gross,
		Net:       position.net,
		Taxes:     position.taxes,
	}, nil
}

// displayName falls back to the code, which is the CNPJ of a fund or the
// ticker of a stock, then to the ISIN and last to the id, because the holding
// refuses a blank name and Pluggy does not promise one for every connector.
func (i investment) displayName() string {
	return cmp.Or(strings.TrimSpace(i.Name), strings.TrimSpace(i.Code), strings.TrimSpace(i.ISIN), i.ID)
}

type position struct {
	gross, net, taxes shared.Money
}

// position takes the net value from balance, which is what the investor gets
// after the taxes, and the gross from amount. Without amount the position has
// no known taxes on top, so the gross is the net. The taxes are the income tax
// plus the financial tax, IOF.
func (i investment) position() (position, error) {
	currency, err := shared.ParseCurrency(i.Currency)
	if err != nil {
		return position{}, err
	}
	net, err := roundedCents(i.Balance)
	if err != nil {
		return position{}, err
	}
	gross, err := optionalCents(i.Amount, net)
	if err != nil {
		return position{}, err
	}
	taxes, err := sumOfCents(i.Taxes, i.Taxes2)
	if err != nil {
		return position{}, err
	}
	return newPosition(currency, gross, net, taxes)
}

func newPosition(currency shared.Currency, gross, net, taxes int64) (position, error) {
	grossMoney, grossErr := shared.NewMoney(gross, currency)
	netMoney, netErr := shared.NewMoney(net, currency)
	taxesMoney, taxesErr := shared.NewMoney(taxes, currency)
	return position{gross: grossMoney, net: netMoney, taxes: taxesMoney}, errors.Join(grossErr, netErr, taxesErr)
}

func optionalCents(value *json.Number, absent int64) (int64, error) {
	if value == nil {
		return absent, nil
	}
	return roundedCents(*value)
}

func sumOfCents(values ...*json.Number) (int64, error) {
	var total int64
	for _, value := range values {
		amount, err := optionalCents(value, 0)
		if err != nil {
			return 0, err
		}
		total += amount
	}
	return total, nil
}
