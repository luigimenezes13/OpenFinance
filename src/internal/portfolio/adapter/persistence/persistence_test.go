package persistence_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

var (
	connectedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	december10  = shared.DateOf(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	december11  = shared.DateOf(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
)

var mementoOptions = cmp.Options{
	cmp.AllowUnexported(connection.ID{}, shared.InvestorID{}, holding.ID{}, holding.Kind{}, holding.Status{}, shared.Currency{}),
	cmp.AllowUnexported(holding.PositionSnapshot{}, holding.Movement{}, holding.MovementKind{}, shared.Money{}, shared.Date{}),
}

func mustID[T any](id T, err error) T {
	if err != nil {
		panic(err)
	}
	return id
}

func brl(cents int64) shared.Money {
	return mustID(shared.NewMoney(cents, shared.BRL))
}

type store struct {
	db          *sql.DB
	connections *persistence.Connections
	holdings    *persistence.Holdings
	history     *persistence.History
}

func newStore(t *testing.T) store {
	t.Helper()
	db := postgrestest.New(t)
	return store{db, persistence.NewConnections(db), persistence.NewHoldings(db), persistence.NewHistory(db)}
}

func (s store) connect(t *testing.T, investor shared.InvestorID, item string) *connection.Connection {
	t.Helper()
	return s.connectAt(t, investor, item, connectedAt)
}

func (s store) connectAt(t *testing.T, investor shared.InvestorID, item string, at time.Time) *connection.Connection {
	t.Helper()
	c := mustID(connection.Open(mustID(connection.NewID(uuid.New())), investor, "mock", item, "Banco Mock", at))
	if err := s.connections.Add(t.Context(), c); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	return c
}

func newHolding(t *testing.T, investor shared.InvestorID, connectionID connection.ID, reference string) *holding.Holding {
	t.Helper()
	return mustID(holding.Open(mustID(holding.NewID(uuid.New())), investor, connectionID, reference, "CDB "+reference, holding.FixedIncome, shared.BRL))
}

func snapshot(asOf shared.Date, net int64) holding.PositionSnapshot {
	return mustID(holding.NewPositionSnapshot(asOf, brl(net+100), brl(net), brl(100)))
}

func movement(reference string, cents int64, at time.Time) holding.Movement {
	return mustID(holding.NewMovement(reference, holding.Contribution, brl(cents), at))
}

func (s store) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestConnections(t *testing.T) {
	s := newStore(t)
	ana := mustID(shared.NewInvestorID(uuid.New()))
	bia := mustID(shared.NewInvestorID(uuid.New()))
	first := s.connectAt(t, ana, "item-1", connectedAt)
	s.connectAt(t, bia, "item-2", connectedAt.Add(time.Minute))
	third := s.connectAt(t, ana, "item-3", connectedAt.Add(2*time.Minute))

	t.Run("should load what it stored", func(t *testing.T) {
		got, err := s.connections.ByID(t.Context(), first.ID())
		if err != nil {
			t.Fatalf("ByID() error = %v", err)
		}
		if diff := cmp.Diff(first.Memento(), got.Memento(), mementoOptions); diff != "" {
			t.Errorf("ByID() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should not find a connection that does not exist", func(t *testing.T) {
		if _, err := s.connections.ByID(t.Context(), mustID(connection.NewID(uuid.New()))); !errors.Is(err, connection.ErrNotFound) {
			t.Errorf("ByID() error = %v, want %v", err, connection.ErrNotFound)
		}
	})
	t.Run("should refuse a second connection of the same item", func(t *testing.T) {
		again := mustID(connection.Open(mustID(connection.NewID(uuid.New())), bia, "mock", "item-1", "Banco Mock", connectedAt))
		if err := s.connections.Add(t.Context(), again); !errors.Is(err, connection.ErrAlreadyConnected) {
			t.Errorf("Add() error = %v, want %v", err, connection.ErrAlreadyConnected)
		}
	})
	t.Run("should list the connections of the investor oldest first", func(t *testing.T) {
		connections, err := s.connections.ByInvestor(t.Context(), ana)
		if err != nil {
			t.Fatalf("ByInvestor() error = %v", err)
		}
		var got []string
		connections.Each(func(c *connection.Connection) { got = append(got, c.ItemReference()) })
		if diff := cmp.Diff([]string{"item-1", "item-3"}, got); diff != "" {
			t.Errorf("ByInvestor() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should save the last synchronization and never move it back", func(t *testing.T) {
		later := connectedAt.Add(48 * time.Hour)
		third.MarkSynchronized(later)
		if err := s.connections.Save(t.Context(), third); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		stale := connection.FromMemento(connection.Memento{ID: third.ID(), Investor: ana, Provider: "mock", ItemReference: "item-3", InstitutionName: "Banco Mock", ConnectedAt: connectedAt, LastSynchronizedAt: connectedAt})
		if err := s.connections.Save(t.Context(), stale); err != nil {
			t.Fatalf("Save(stale) error = %v", err)
		}

		got, _ := s.connections.ByID(t.Context(), third.ID())
		if at := got.Memento().LastSynchronizedAt; !at.Equal(later) {
			t.Errorf("LastSynchronizedAt = %v, want %v", at, later)
		}
	})
}

func TestHoldings(t *testing.T) {
	t.Run("should load what it stored", func(t *testing.T) {
		s := newStore(t)
		ana := mustID(shared.NewInvestorID(uuid.New()))
		c := s.connect(t, ana, "item-1")
		h := newHolding(t, ana, c.ID(), "cdb-1")
		h.Record(snapshot(december11, 1000))
		h.Register(movement("mv-1", 500, connectedAt))

		if err := s.holdings.SaveAll(t.Context(), holding.NewHoldings(h)); err != nil {
			t.Fatalf("SaveAll() error = %v", err)
		}
		loaded, err := s.holdings.ByConnection(t.Context(), c.ID())
		if err != nil {
			t.Fatalf("ByConnection() error = %v", err)
		}

		want := h.Memento()
		want.MovementReferences, want.PendingMovements = []string{"mv-1"}, nil
		var got []holding.Memento
		loaded.Each(func(l *holding.Holding) { got = append(got, l.Memento()) })
		if diff := cmp.Diff([]holding.Memento{want}, got, mementoOptions); diff != "" {
			t.Errorf("ByConnection() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should keep one snapshot per day and each movement once", func(t *testing.T) {
		s := newStore(t)
		ana := mustID(shared.NewInvestorID(uuid.New()))
		c := s.connect(t, ana, "item-1")
		h := newHolding(t, ana, c.ID(), "cdb-1")
		h.Record(snapshot(december10, 900))
		h.Register(movement("mv-1", 500, connectedAt))
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(h))

		for _, net := range []int64{1000, 1100} {
			loaded, _ := s.holdings.ByConnection(t.Context(), c.ID())
			loaded.Each(func(l *holding.Holding) {
				l.Record(snapshot(december11, net))
				l.Register(movement("mv-1", 500, connectedAt))
			})
			if err := s.holdings.SaveAll(t.Context(), loaded); err != nil {
				t.Fatalf("SaveAll() error = %v", err)
			}
		}

		got := []int{s.count(t, "portfolio_holdings"), s.count(t, "portfolio_position_snapshots"), s.count(t, "portfolio_movements")}
		if diff := cmp.Diff([]int{1, 2, 1}, got); diff != "" {
			t.Errorf("rows of holdings, snapshots, movements mismatch (-want +got):\n%s", diff)
		}
		loaded, _ := s.holdings.ByConnection(t.Context(), c.ID())
		loaded.Each(func(l *holding.Holding) {
			if latest := l.Memento().LatestSnapshot; latest.Net().Cents() != 1100 || !latest.AsOf().Equal(december11) {
				t.Errorf("latest snapshot = %v, want 1100 on %v", latest, december11)
			}
		})
	})
	t.Run("should save a withdrawal", func(t *testing.T) {
		s := newStore(t)
		ana := mustID(shared.NewInvestorID(uuid.New()))
		c := s.connect(t, ana, "item-1")
		h := newHolding(t, ana, c.ID(), "cdb-1")
		h.Record(snapshot(december10, 900))
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(h))
		h.Withdraw(december11)
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(h))

		loaded, _ := s.holdings.ByInvestor(t.Context(), ana)
		if got := loaded.Active().Count(); got != 0 {
			t.Errorf("active holdings = %d, want none", got)
		}
	})
	t.Run("should refuse a holding another synchronization opened", func(t *testing.T) {
		s := newStore(t)
		ana := mustID(shared.NewInvestorID(uuid.New()))
		c := s.connect(t, ana, "item-1")
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(newHolding(t, ana, c.ID(), "cdb-1")))
		other := newHolding(t, ana, c.ID(), "etf-1")

		err := s.holdings.SaveAll(t.Context(), holding.NewHoldings(other, newHolding(t, ana, c.ID(), "cdb-1")))

		if !errors.Is(err, holding.ErrConflict) {
			t.Fatalf("SaveAll() error = %v, want %v", err, holding.ErrConflict)
		}
		if got := s.count(t, "portfolio_holdings"); got != 1 {
			t.Errorf("holdings = %d, want 1: nothing of the refused save stays", got)
		}
	})
	t.Run("should list only the holdings of the investor", func(t *testing.T) {
		s := newStore(t)
		ana := mustID(shared.NewInvestorID(uuid.New()))
		bia := mustID(shared.NewInvestorID(uuid.New()))
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(newHolding(t, ana, s.connect(t, ana, "item-1").ID(), "cdb-1")))
		s.holdings.SaveAll(t.Context(), holding.NewHoldings(newHolding(t, bia, s.connect(t, bia, "item-2").ID(), "cdb-2")))

		loaded, err := s.holdings.ByInvestor(t.Context(), ana)
		if err != nil {
			t.Fatalf("ByInvestor() error = %v", err)
		}
		var got []string
		loaded.Each(func(h *holding.Holding) { got = append(got, h.Reference()) })
		if diff := cmp.Diff([]string{"cdb-1"}, got); diff != "" {
			t.Errorf("ByInvestor() mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestHistory(t *testing.T) {
	s := newStore(t)
	ana := mustID(shared.NewInvestorID(uuid.New()))
	bia := mustID(shared.NewInvestorID(uuid.New()))
	c := s.connect(t, ana, "item-1")
	h := newHolding(t, ana, c.ID(), "cdb-1")
	h.Record(snapshot(december10, 900))
	h.Register(movement("mv-1", 500, december10.Time().Add(15*time.Hour)))
	s.holdings.SaveAll(t.Context(), holding.NewHoldings(h))
	h.Record(snapshot(december11, 1000))
	h.Register(movement("mv-2", 700, december11.Time().Add(23*time.Hour)))
	s.holdings.SaveAll(t.Context(), holding.NewHoldings(h))
	other := newHolding(t, bia, s.connect(t, bia, "item-2").ID(), "cdb-2")
	other.Record(snapshot(december11, 5000))
	other.Register(movement("mv-3", 5000, december11.Time()))
	s.holdings.SaveAll(t.Context(), holding.NewHoldings(other))

	tests := []struct {
		name          string
		from          shared.Date
		to            shared.Date
		wantPositions []int64
		wantMovements []string
	}{
		{"should read every day of the period, both ends included", december10, december11, []int64{900, 1000}, []string{"mv-1", "mv-2"}},
		{"should read only the days of the period", december11, december11, []int64{1000}, []string{"mv-2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			period := mustID(shared.NewDateRange(tt.from, tt.to))
			positions, err := s.history.Positions(t.Context(), ana, period)
			if err != nil {
				t.Fatalf("Positions() error = %v", err)
			}
			movements, err := s.history.Movements(t.Context(), ana, period)
			if err != nil {
				t.Fatalf("Movements() error = %v", err)
			}

			var gotPositions []int64
			for _, p := range positions {
				gotPositions = append(gotPositions, p.Snapshot.Net().Cents())
			}
			var gotMovements []string
			for _, m := range movements {
				gotMovements = append(gotMovements, m.Movement.Reference())
			}
			if diff := cmp.Diff(tt.wantPositions, gotPositions); diff != "" {
				t.Errorf("Positions() mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantMovements, gotMovements); diff != "" {
				t.Errorf("Movements() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should read everything recorded up to a day, from the first day ever", func(t *testing.T) {
		positions, err := s.history.Positions(t.Context(), ana, shared.Until(december10))
		if err != nil {
			t.Fatalf("Positions() error = %v", err)
		}
		movements, err := s.history.Movements(t.Context(), ana, shared.Until(december10))
		if err != nil {
			t.Fatalf("Movements() error = %v", err)
		}
		if len(positions) != 1 || positions[0].Snapshot.Net().Cents() != 900 || len(movements) != 1 || movements[0].Movement.Reference() != "mv-1" {
			t.Errorf("Until(december 10) = %v, %v, want the snapshot of 900 and mv-1", positions, movements)
		}
	})
	t.Run("should tell which holding recorded each entry", func(t *testing.T) {
		period := mustID(shared.NewDateRange(december11, december11))
		positions, _ := s.history.Positions(t.Context(), ana, period)
		movements, _ := s.history.Movements(t.Context(), ana, period)
		if positions[0].Holding != h.ID() || movements[0].Holding != h.ID() {
			t.Errorf("holdings of the entries = %v, %v, want %v", positions[0].Holding, movements[0].Holding, h.ID())
		}
	})
}
