package holding_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var (
	ana         = mustID(shared.NewInvestorID(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01")))
	connectionA = mustID(connection.NewID(uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60")))
	connectionB = mustID(connection.NewID(uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f61")))
	holdingA    = mustID(holding.NewID(uuid.MustParse("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b50")))
	holdingB    = mustID(holding.NewID(uuid.MustParse("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b51")))
	holdingC    = mustID(holding.NewID(uuid.MustParse("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b52")))

	december10 = shared.DateOf(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	december11 = shared.DateOf(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
)

func mustID[T any](id T, err error) T {
	if err != nil {
		panic(err)
	}
	return id
}

func openHolding(t *testing.T) *holding.Holding {
	t.Helper()
	h, err := holding.Open(holdingA, ana, connectionA, "cdb-1", "CDB Banco Mock", holding.FixedIncome, shared.BRL)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return h
}

func snapshot(t *testing.T, asOf shared.Date, net int64) holding.PositionSnapshot {
	t.Helper()
	s, err := holding.NewPositionSnapshot(asOf, brl(t, net+10), brl(t, net), brl(t, 10))
	if err != nil {
		t.Fatalf("NewPositionSnapshot() error = %v", err)
	}
	return s
}

func movement(t *testing.T, reference string, cents int64) holding.Movement {
	t.Helper()
	m, err := holding.NewMovement(reference, holding.Contribution, brl(t, cents), time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewMovement() error = %v", err)
	}
	return m
}

func eventNames(recorded []events.Event) []string {
	var names []string
	for _, e := range recorded {
		names = append(names, e.Name())
	}
	return names
}

func TestOpen(t *testing.T) {
	tests := []struct {
		name      string
		id        holding.ID
		reference string
		label     string
		kind      holding.Kind
		currency  shared.Currency
		wantErr   error
	}{
		{"should open a holding", holdingA, "cdb-1", "CDB", holding.FixedIncome, shared.BRL, nil},
		{"should refuse an empty reference", holdingA, " ", "CDB", holding.FixedIncome, shared.BRL, holding.ErrReference},
		{"should refuse an empty name", holdingA, "cdb-1", " ", holding.FixedIncome, shared.BRL, holding.ErrName},
		{"should refuse a holding without kind", holdingA, "cdb-1", "CDB", holding.Kind{}, shared.BRL, holding.ErrKind},
		{"should refuse a holding without currency", holdingA, "cdb-1", "CDB", holding.FixedIncome, shared.Currency{}, shared.ErrCurrency},
		{"should refuse a holding without id", holding.ID{}, "cdb-1", "CDB", holding.FixedIncome, shared.BRL, shared.ErrIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := holding.Open(tt.id, ana, connectionA, tt.reference, tt.label, tt.kind, tt.currency)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Open() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRecord(t *testing.T) {
	tests := []struct {
		name       string
		records    func(t *testing.T) []holding.PositionSnapshot
		wantNet    int64
		wantAsOf   shared.Date
		wantEvents []string
	}{
		{
			"should keep the first snapshot",
			func(t *testing.T) []holding.PositionSnapshot {
				return []holding.PositionSnapshot{snapshot(t, december10, 100)}
			},
			100, december10, []string{"PositionRecorded"},
		},
		{
			"should move to a newer snapshot",
			func(t *testing.T) []holding.PositionSnapshot {
				return []holding.PositionSnapshot{snapshot(t, december10, 100), snapshot(t, december11, 120)}
			},
			120, december11, []string{"PositionRecorded", "PositionRecorded"},
		},
		{
			"should ignore a snapshot older than the latest",
			func(t *testing.T) []holding.PositionSnapshot {
				return []holding.PositionSnapshot{snapshot(t, december11, 120), snapshot(t, december10, 100)}
			},
			120, december11, []string{"PositionRecorded"},
		},
		{
			"should replace the snapshot of the same day",
			func(t *testing.T) []holding.PositionSnapshot {
				return []holding.PositionSnapshot{snapshot(t, december11, 120), snapshot(t, december11, 130)}
			},
			130, december11, []string{"PositionRecorded", "PositionRecorded"},
		},
		{
			"should ignore the same snapshot twice",
			func(t *testing.T) []holding.PositionSnapshot {
				return []holding.PositionSnapshot{snapshot(t, december11, 120), snapshot(t, december11, 120)}
			},
			120, december11, []string{"PositionRecorded"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openHolding(t)
			for _, s := range tt.records(t) {
				if err := h.Record(s); err != nil {
					t.Fatalf("Record(%v) error = %v", s, err)
				}
			}
			latest := h.Memento().LatestSnapshot
			if latest == nil || latest.Net().Cents() != tt.wantNet || !latest.AsOf().Equal(tt.wantAsOf) {
				t.Errorf("latest snapshot = %v, want net %d on %v", latest, tt.wantNet, tt.wantAsOf)
			}
			if diff := cmp.Diff(tt.wantEvents, eventNames(h.RecordedEvents())); diff != "" {
				t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should refuse a snapshot in another currency", func(t *testing.T) {
		h := openHolding(t)
		s, _ := holding.NewPositionSnapshot(december11, usd(t, 10), usd(t, 10), usd(t, 0))
		if err := h.Record(s); !errors.Is(err, shared.ErrCurrencyMismatch) {
			t.Errorf("Record(USD) error = %v, want %v", err, shared.ErrCurrencyMismatch)
		}
	})
	t.Run("should describe the recorded position in the event", func(t *testing.T) {
		h := openHolding(t)
		s := snapshot(t, december11, 120)
		h.Record(s)

		event, ok := h.RecordedEvents()[0].(holding.PositionRecorded)
		if !ok || event.Holding() != holdingA || event.Investor() != ana || event.Snapshot() != s || !event.OccurredAt().Equal(december11.Time()) {
			t.Errorf("PositionRecorded = %+v, want the snapshot %v of %v", event, s, holdingA)
		}
	})
}

func TestRegister(t *testing.T) {
	t.Run("should register a new movement once", func(t *testing.T) {
		h := openHolding(t)
		for range 2 {
			if err := h.Register(movement(t, "mv-1", 100)); err != nil {
				t.Fatalf("Register() error = %v", err)
			}
		}
		if got := h.Memento().PendingMovements; len(got) != 1 {
			t.Errorf("PendingMovements = %v, want one", got)
		}
		if diff := cmp.Diff([]string{"MovementRegistered"}, eventNames(h.RecordedEvents())); diff != "" {
			t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should ignore a movement it already had when it was loaded", func(t *testing.T) {
		m := openHolding(t).Memento()
		m.MovementReferences = []string{"mv-1"}
		h := holding.FromMemento(m)

		if err := h.Register(movement(t, "mv-1", 100)); err != nil {
			t.Fatalf("Register() error = %v", err)
		}
		if got := h.RecordedEvents(); len(got) != 0 {
			t.Errorf("RecordedEvents() = %v, want none", got)
		}
	})
	t.Run("should refuse a movement in another currency", func(t *testing.T) {
		h := openHolding(t)
		m, _ := holding.NewMovement("mv-1", holding.Contribution, usd(t, 100), time.Now())
		if err := h.Register(m); !errors.Is(err, shared.ErrCurrencyMismatch) {
			t.Errorf("Register(USD) error = %v, want %v", err, shared.ErrCurrencyMismatch)
		}
	})
	t.Run("should describe the movement in the event", func(t *testing.T) {
		h := openHolding(t)
		m := movement(t, "mv-1", 100)
		h.Register(m)

		event, ok := h.RecordedEvents()[0].(holding.MovementRegistered)
		if !ok || event.Holding() != holdingA || event.Investor() != ana || event.Movement() != m || !event.OccurredAt().Equal(m.OccurredAt()) {
			t.Errorf("MovementRegistered = %+v, want the movement %v of %v", event, m, holdingA)
		}
	})
}

func TestWithdraw(t *testing.T) {
	t.Run("should end with a snapshot worth zero", func(t *testing.T) {
		h := openHolding(t)
		h.Record(snapshot(t, december10, 100))

		h.Withdraw(december11)

		latest := h.Memento().LatestSnapshot
		if !h.IsWithdrawn() || latest == nil || !latest.Net().IsZero() || !latest.Gross().IsZero() || !latest.AsOf().Equal(december11) {
			t.Errorf("after Withdraw(%v): withdrawn %v, latest %v, want withdrawn with zero on %v", december11, h.IsWithdrawn(), latest, december11)
		}
	})
	t.Run("should never date the final snapshot before the latest", func(t *testing.T) {
		h := openHolding(t)
		h.Record(snapshot(t, december11, 100))

		h.Withdraw(december10)

		if latest := h.Memento().LatestSnapshot; !latest.Net().IsZero() || !latest.AsOf().Equal(december11) {
			t.Errorf("latest = %v, want zero on %v", latest, december11)
		}
	})
	t.Run("should withdraw once", func(t *testing.T) {
		h := openHolding(t)
		h.Withdraw(december10)
		h.Withdraw(december11)

		if diff := cmp.Diff([]string{"PositionRecorded"}, eventNames(h.RecordedEvents())); diff != "" {
			t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should ignore snapshots after the withdrawal", func(t *testing.T) {
		h := openHolding(t)
		h.Withdraw(december10)
		h.RecordedEvents()

		if err := h.Record(snapshot(t, december11, 100)); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
		if latest := h.Memento().LatestSnapshot; !latest.Net().IsZero() {
			t.Errorf("latest = %v, want zero", latest)
		}
	})
}

func TestHoldingMemento(t *testing.T) {
	t.Run("should come back the same from its memento", func(t *testing.T) {
		h := openHolding(t)
		h.Record(snapshot(t, december11, 120))
		h.Register(movement(t, "mv-1", 100))

		want := h.Memento()
		got := holding.FromMemento(want).Memento()

		if diff := cmp.Diff(want, got, holdingOptions); diff != "" {
			t.Errorf("FromMemento(Memento()) mismatch (-want +got):\n%s", diff)
		}
	})
}

var holdingOptions = cmp.Options{
	cmp.AllowUnexported(holding.ID{}, shared.InvestorID{}, connection.ID{}, holding.Kind{}, holding.Status{}, shared.Currency{}),
	cmp.AllowUnexported(holding.PositionSnapshot{}, holding.Movement{}, holding.MovementKind{}, shared.Money{}, shared.Date{}),
}
