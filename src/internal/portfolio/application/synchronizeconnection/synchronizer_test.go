package synchronizeconnection_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/synchronizeconnection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var (
	connectedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	now         = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
)

func mustID[T any](id T, err error) T {
	if err != nil {
		panic(err)
	}
	return id
}

func brl(cents int64) shared.Money {
	return mustID(shared.NewMoney(cents, shared.BRL))
}

type fixture struct {
	investor     shared.InvestorID
	connection   connection.ID
	connections  *memory.Connections
	holdings     *memory.Holdings
	provider     *memory.Provider
	unitOfWork   *memory.UnitOfWork
	synchronizer *synchronizeconnection.Synchronizer
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{
		investor:    mustID(shared.NewInvestorID(uuid.New())),
		connection:  mustID(connection.NewID(uuid.New())),
		connections: &memory.Connections{},
		holdings:    &memory.Holdings{},
		provider:    &memory.Provider{Named: "mock", Reported: reportedHoldings(), ReportedMovement: reportedMovements()},
		unitOfWork:  &memory.UnitOfWork{},
	}
	c, err := connection.Open(f.connection, f.investor, "mock", "item-1", "Banco Mock", connectedAt)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := f.connections.Add(t.Context(), c); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	f.synchronizer = synchronizeconnection.New(synchronizeconnection.Dependencies{
		Connections: f.connections,
		Holdings:    f.holdings,
		Provider:    f.provider,
		UnitOfWork:  f.unitOfWork,
		Now:         func() time.Time { return now },
		NewID:       uuid.New,
	})
	return f
}

func reportedHoldings() []institution.ReportedHolding {
	return []institution.ReportedHolding{
		{Reference: "cdb-1", Name: "CDB", Kind: holding.FixedIncome, Currency: shared.BRL, Status: institution.StillHeld, AsOf: now, Gross: brl(105000), Net: brl(104000), Taxes: brl(1000)},
		{Reference: "etf-1", Name: "ETF", Kind: holding.ETF, Currency: shared.BRL, Status: institution.WithdrawnInFull, AsOf: now, Gross: brl(0), Net: brl(0), Taxes: brl(0)},
	}
}

func reportedMovements() map[string][]institution.ReportedMovement {
	return map[string][]institution.ReportedMovement{
		"cdb-1": {{Reference: "mv-1", Kind: holding.Contribution, Amount: brl(100000), OccurredAt: connectedAt}},
		"etf-1": {{Reference: "mv-2", Kind: holding.Withdrawal, Amount: brl(5000), OccurredAt: now}},
	}
}

func TestSynchronize(t *testing.T) {
	t.Run("should record the holdings and movements the institution reported", func(t *testing.T) {
		f := newFixture(t)

		result, err := f.synchronizer.Synchronize(t.Context(), f.investor, f.connection)

		if err != nil {
			t.Fatalf("Synchronize() error = %v", err)
		}
		if result.Holdings != 2 || !result.Connection.LastSynchronizedAt.Equal(now) {
			t.Errorf("Synchronize() = %+v, want 2 holdings synchronized at %v", result, now)
		}
		want := []string{"PositionRecorded", "MovementRegistered", "PositionRecorded", "MovementRegistered"}
		if diff := cmp.Diff(want, f.unitOfWork.Names()); diff != "" {
			t.Errorf("committed events mismatch (-want +got):\n%s", diff)
		}
		stored, _ := f.holdings.ByConnection(t.Context(), f.connection)
		if got := stored.Active().Count(); got != 1 {
			t.Errorf("active holdings = %d, want 1, the other one was withdrawn", got)
		}
	})
	t.Run("should change nothing when synchronized twice", func(t *testing.T) {
		f := newFixture(t)
		f.synchronizer.Synchronize(t.Context(), f.investor, f.connection)

		if _, err := f.synchronizer.Synchronize(t.Context(), f.investor, f.connection); err != nil {
			t.Fatalf("second Synchronize() error = %v", err)
		}

		if got := len(f.unitOfWork.Names()); got != 4 {
			t.Errorf("committed events = %v, want the 4 of the first synchronization", f.unitOfWork.Names())
		}
		stored, _ := f.holdings.ByConnection(t.Context(), f.connection)
		if got := stored.Count(); got != 2 {
			t.Errorf("stored holdings = %d, want 2", got)
		}
	})
	t.Run("should read movements from the day of the last synchronization", func(t *testing.T) {
		f := newFixture(t)
		f.synchronizer.Synchronize(t.Context(), f.investor, f.connection)
		f.synchronizer.Synchronize(t.Context(), f.investor, f.connection)

		day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
		want := []time.Time{{}, {}, day, day}
		if diff := cmp.Diff(want, f.provider.Since); diff != "" {
			t.Errorf("since of each Movements call mismatch (-want +got):\n%s", diff)
		}
	})
}

// transactionSpy counts the calls to the provider made before the
// transaction opened.
type transactionSpy struct {
	memory.UnitOfWork
	provider        *memory.Provider
	askedBeforeOpen int
}

func (s *transactionSpy) Run(ctx context.Context, change func(ctx context.Context, outbox events.Outbox) error) error {
	s.askedBeforeOpen = len(s.provider.Since)
	return s.UnitOfWork.Run(ctx, change)
}

func TestSynchronizeTransaction(t *testing.T) {
	t.Run("should ask the institution for everything before the transaction opens", func(t *testing.T) {
		f := newFixture(t)
		spy := &transactionSpy{provider: f.provider}
		synchronizer := synchronizeconnection.New(synchronizeconnection.Dependencies{
			Connections: f.connections, Holdings: f.holdings, Provider: f.provider, UnitOfWork: spy, Now: func() time.Time { return now }, NewID: uuid.New,
		})

		if _, err := synchronizer.Synchronize(t.Context(), f.investor, f.connection); err != nil {
			t.Fatalf("Synchronize() error = %v", err)
		}

		if spy.askedBeforeOpen != 2 {
			t.Errorf("movements asked before the transaction = %d, want both", spy.askedBeforeOpen)
		}
	})
}

func TestSynchronizeRefusals(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(f *fixture)
		wantErr error
	}{
		{"should refuse the connection of another investor", func(f *fixture) { f.investor = mustID(shared.NewInvestorID(uuid.New())) }, shared.ErrForbidden},
		{"should refuse a connection that does not exist", func(f *fixture) { f.connection = mustID(connection.NewID(uuid.New())) }, connection.ErrNotFound},
		{"should refuse a connection of another provider", func(f *fixture) { f.provider.Named = "pluggy" }, connection.ErrProviderMismatch},
		{"should pass on an expired consent", func(f *fixture) { f.provider.Failure = institution.ErrConsentExpired }, institution.ErrConsentExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.arrange(&f)

			_, err := f.synchronizer.Synchronize(t.Context(), f.investor, f.connection)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Synchronize() error = %v, want %v", err, tt.wantErr)
			}
			if got := f.unitOfWork.Names(); len(got) != 0 {
				t.Errorf("committed events = %v, want none", got)
			}
		})
	}
	t.Run("should store nothing when one holding is invalid", func(t *testing.T) {
		f := newFixture(t)
		f.provider.Reported[1].Currency = shared.USD

		if _, err := f.synchronizer.Synchronize(t.Context(), f.investor, f.connection); !errors.Is(err, shared.ErrCurrencyMismatch) {
			t.Fatalf("Synchronize() error = %v, want %v", err, shared.ErrCurrencyMismatch)
		}
		stored, _ := f.holdings.ByConnection(t.Context(), f.connection)
		if got := stored.Count(); got != 0 {
			t.Errorf("stored holdings = %d, want none", got)
		}
	})
}
