package performance_test

import (
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	cdb  = holdingID("00000000-0000-0000-0000-00000000000a")
	fund = holdingID("00000000-0000-0000-0000-00000000000b")
	etf  = holdingID("00000000-0000-0000-0000-00000000000c")
)

var moneyOptions = cmp.AllowUnexported(shared.Money{}, shared.Currency{})

func holdingID(text string) holding.ID {
	return must(holding.NewID(uuid.MustParse(text)))
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func december(number int) shared.Date {
	return shared.DateOf(time.Date(2026, time.December, number, 0, 0, 0, 0, time.UTC))
}

func november(number int) shared.Date {
	return shared.DateOf(time.Date(2026, time.November, number, 0, 0, 0, 0, time.UTC))
}

func rate(numerator, denominator int64) shared.Rate {
	return must(shared.NewRate(numerator, denominator))
}

func brl(cents int64) shared.Money {
	return shared.BRL.Cents(cents)
}

func position(id holding.ID, asOf shared.Date, net int64) holding.RecordedPosition {
	return positionIn(shared.BRL, id, asOf, net)
}

func positionIn(currency shared.Currency, id holding.ID, asOf shared.Date, net int64) holding.RecordedPosition {
	amount := currency.Cents(net)
	snapshot := must(holding.NewPositionSnapshot(asOf, amount, amount, currency.Cents(0)))
	return holding.RecordedPosition{Holding: id, Snapshot: snapshot}
}

func moved(id holding.ID, kind holding.MovementKind, cents int64, on shared.Date) holding.RecordedMovement {
	return movedIn(shared.BRL, id, kind, cents, on)
}

func movedIn(currency shared.Currency, id holding.ID, kind holding.MovementKind, cents int64, on shared.Date) holding.RecordedMovement {
	occurredAt := on.Time().Add(15 * time.Hour)
	movement := must(holding.NewMovement(uuid.NewString(), kind, currency.Cents(cents), occurredAt))
	return holding.RecordedMovement{Holding: id, Movement: movement}
}
