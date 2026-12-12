package consolidateportfolio_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/consolidateportfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var today = shared.DateOf(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))

func mustID[T any](id T, err error) T {
	if err != nil {
		panic(err)
	}
	return id
}

type portfolioBuilder struct {
	t           *testing.T
	connections *memory.Connections
	holdings    *memory.Holdings
}

func (b portfolioBuilder) connect(investor shared.InvestorID, institutionName string) connection.ID {
	id := mustID(connection.NewID(uuid.New()))
	c := mustID(connection.Open(id, investor, "mock", uuid.NewString(), institutionName, time.Now()))
	if err := b.connections.Add(b.t.Context(), c); err != nil {
		b.t.Fatalf("Add() error = %v", err)
	}
	return id
}

func (b portfolioBuilder) hold(investor shared.InvestorID, connectionID connection.ID, name string, kind holding.Kind, net int64, withdrawn bool) {
	h := mustID(holding.Open(mustID(holding.NewID(uuid.New())), investor, connectionID, name, name, kind, shared.BRL))
	amount := mustID(shared.NewMoney(net, shared.BRL))
	h.Record(mustID(holding.NewPositionSnapshot(today, amount, amount, shared.ZeroMoney(shared.BRL))))
	if withdrawn {
		h.Withdraw(today)
	}
	if err := b.holdings.SaveAll(b.t.Context(), holding.NewHoldings(h)); err != nil {
		b.t.Fatalf("SaveAll() error = %v", err)
	}
}

func TestConsolidate(t *testing.T) {
	ana := mustID(shared.NewInvestorID(uuid.New()))
	bia := mustID(shared.NewInvestorID(uuid.New()))
	b := portfolioBuilder{t, &memory.Connections{}, &memory.Holdings{}}
	bankA := b.connect(ana, "Banco A")
	bankB := b.connect(ana, "Banco B")
	bankOfBia := b.connect(bia, "Banco A")
	b.hold(ana, bankA, "CDB", holding.FixedIncome, 100000, false)
	b.hold(ana, bankB, "ETF", holding.ETF, 30000, false)
	b.hold(ana, bankB, "Fundo resgatado", holding.MutualFund, 99999, true)
	b.hold(bia, bankOfBia, "CDB da Bia", holding.FixedIncome, 70000, false)
	consolidator := consolidateportfolio.New(b.connections, b.holdings)

	portfolio, err := consolidator.Consolidate(t.Context(), ana)
	if err != nil {
		t.Fatalf("Consolidate() error = %v", err)
	}

	t.Run("should list the active holdings of the investor with their institution", func(t *testing.T) {
		var got [][2]string
		for _, h := range portfolio.Holdings {
			got = append(got, [2]string{h.Name, h.InstitutionName})
		}
		if diff := cmp.Diff([][2]string{{"CDB", "Banco A"}, {"ETF", "Banco B"}}, got); diff != "" {
			t.Errorf("holdings mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should total by institution, kind and currency", func(t *testing.T) {
		want := consolidateportfolio.Portfolio{
			Holdings:      portfolio.Holdings,
			ByInstitution: []view.Subtotal{{Label: "Banco A", Currency: "BRL", Net: 100000}, {Label: "Banco B", Currency: "BRL", Net: 30000}},
			ByKind:        []view.Subtotal{{Label: "etf", Currency: "BRL", Net: 30000}, {Label: "fixed_income", Currency: "BRL", Net: 100000}},
			ByCurrency:    []view.Subtotal{{Label: "BRL", Currency: "BRL", Net: 130000}},
		}
		if diff := cmp.Diff(want, portfolio); diff != "" {
			t.Errorf("Consolidate() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should answer an empty portfolio for an investor without holdings", func(t *testing.T) {
		empty, err := consolidator.Consolidate(t.Context(), mustID(shared.NewInvestorID(uuid.New())))
		if err != nil {
			t.Fatalf("Consolidate() error = %v", err)
		}
		want := consolidateportfolio.Portfolio{Holdings: []view.Holding{}, ByInstitution: []view.Subtotal{}, ByKind: []view.Subtotal{}, ByCurrency: []view.Subtotal{}}
		if diff := cmp.Diff(want, empty); diff != "" {
			t.Errorf("Consolidate() mismatch (-want +got):\n%s", diff)
		}
	})
}
