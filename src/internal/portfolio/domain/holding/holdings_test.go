package holding_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type directory map[connection.ID]string

func (d directory) InstitutionOf(id connection.ID) string { return d[id] }

type line struct {
	Label    string
	Currency string
	Net      int64
}

func lines(subtotals holding.Subtotals) []line {
	var got []line
	subtotals.Each(func(s holding.Subtotal) {
		got = append(got, line{s.Label(), s.Net().Currency().Code(), s.Net().Cents()})
	})
	return got
}

func held(t *testing.T, id holding.ID, connectionID connection.ID, kind holding.Kind, net shared.Money) *holding.Holding {
	t.Helper()
	h, err := holding.Open(id, ana, connectionID, id.String(), "Posição", kind, net.Currency())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	s, err := holding.NewPositionSnapshot(december11, net, net, shared.ZeroMoney(net.Currency()))
	if err != nil {
		t.Fatalf("NewPositionSnapshot() error = %v", err)
	}
	if err := h.Record(s); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	return h
}

func TestConsolidate(t *testing.T) {
	names := directory{connectionA: "Banco A", connectionB: "Banco B"}
	holdings := holding.NewHoldings(
		held(t, holdingA, connectionA, holding.FixedIncome, brl(t, 100000)),
		held(t, holdingB, connectionA, holding.ETF, brl(t, 50000)),
		held(t, holdingC, connectionB, holding.FixedIncome, usd(t, 2000)),
	)

	consolidation := holdings.Consolidate(names)

	tests := []struct {
		name string
		got  []line
		want []line
	}{
		{
			"should total each institution in each currency",
			lines(consolidation.ByInstitution()),
			[]line{{"Banco A", "BRL", 150000}, {"Banco B", "USD", 2000}},
		},
		{
			"should total each kind in each currency",
			lines(consolidation.ByKind()),
			[]line{{"etf", "BRL", 50000}, {"fixed_income", "BRL", 100000}, {"fixed_income", "USD", 2000}},
		},
		{
			"should total each currency",
			lines(consolidation.ByCurrency()),
			[]line{{"BRL", "BRL", 150000}, {"USD", "USD", 2000}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, tt.got); diff != "" {
				t.Errorf("subtotals mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should leave out a holding without snapshot", func(t *testing.T) {
		empty, _ := holding.Open(holdingA, ana, connectionA, "new", "Nova", holding.Equity, shared.BRL)
		got := lines(holding.NewHoldings(empty).Consolidate(names).ByCurrency())
		if len(got) != 0 {
			t.Errorf("ByCurrency() = %v, want none", got)
		}
	})
}

func TestActive(t *testing.T) {
	t.Run("should leave out withdrawn holdings", func(t *testing.T) {
		withdrawn := held(t, holdingB, connectionA, holding.ETF, brl(t, 500))
		withdrawn.Withdraw(december11)
		holdings := holding.NewHoldings(held(t, holdingA, connectionA, holding.FixedIncome, brl(t, 100)), withdrawn)

		var got []holding.ID
		holdings.Active().Each(func(h *holding.Holding) { got = append(got, h.ID()) })

		if diff := cmp.Diff([]holding.ID{holdingA}, got, holdingOptions); diff != "" {
			t.Errorf("Active() mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestTrack(t *testing.T) {
	t.Run("should find a holding it already has", func(t *testing.T) {
		holdings := holding.NewHoldings(openHolding(t))
		got, err := holdings.Track("cdb-1", func() (*holding.Holding, error) { return nil, errors.New("opened") })
		if err != nil || got.ID() != holdingA {
			t.Errorf("Track(cdb-1) = %v, %v, want %v", got, err, holdingA)
		}
	})
	t.Run("should open and keep a holding it does not have", func(t *testing.T) {
		holdings := holding.NewHoldings()
		opened := openHolding(t)
		got, err := holdings.Track("cdb-1", func() (*holding.Holding, error) { return opened, nil })
		if err != nil || got != opened {
			t.Fatalf("Track(cdb-1) = %v, %v, want the opened holding", got, err)
		}
		if again, _ := holdings.Track("cdb-1", nil); again != opened {
			t.Errorf("second Track(cdb-1) = %v, want the opened holding", again)
		}
	})
	t.Run("should pass on the error of opening", func(t *testing.T) {
		holdings := holding.NewHoldings()
		failure := errors.New("refused")
		if _, err := holdings.Track("cdb-1", func() (*holding.Holding, error) { return nil, failure }); !errors.Is(err, failure) {
			t.Errorf("Track() error = %v, want %v", err, failure)
		}
	})
}

func TestHoldingsRecordedEvents(t *testing.T) {
	t.Run("should pull the events of every holding", func(t *testing.T) {
		holdings := holding.NewHoldings(
			held(t, holdingA, connectionA, holding.FixedIncome, brl(t, 100)),
			held(t, holdingB, connectionA, holding.ETF, brl(t, 200)),
		)
		if diff := cmp.Diff([]string{"PositionRecorded", "PositionRecorded"}, eventNames(holdings.RecordedEvents())); diff != "" {
			t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
		}
	})
}
