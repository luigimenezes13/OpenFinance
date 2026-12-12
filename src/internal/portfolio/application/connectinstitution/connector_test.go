package connectinstitution_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/connectinstitution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	now          = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	connectionID = uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60")
	ana, _       = shared.NewInvestorID(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01"))
	bia, _       = shared.NewInvestorID(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a02"))
)

type fixture struct {
	connector  *connectinstitution.Connector
	dispatcher *memory.Dispatcher
}

func newFixture(provider *memory.Provider, newID func() uuid.UUID) fixture {
	dispatcher := &memory.Dispatcher{}
	connector := connectinstitution.New(&memory.Connections{}, provider, dispatcher, func() time.Time { return now }, newID)
	return fixture{connector, dispatcher}
}

func TestConnect(t *testing.T) {
	t.Run("should connect the institution of the item", func(t *testing.T) {
		f := newFixture(&memory.Provider{Named: "mock", InstitutionName: "Banco Mock"}, func() uuid.UUID { return connectionID })

		got, err := f.connector.Connect(t.Context(), ana, "item-1")

		if err != nil {
			t.Fatalf("Connect() error = %v", err)
		}
		want := view.Connection{ID: connectionID, Provider: "mock", ItemReference: "item-1", InstitutionName: "Banco Mock", ConnectedAt: now}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Connect() mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([]string{"InstitutionConnected"}, f.dispatcher.Names()); diff != "" {
			t.Errorf("dispatched events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should refuse an item that is already connected", func(t *testing.T) {
		f := newFixture(&memory.Provider{Named: "mock", InstitutionName: "Banco Mock"}, uuid.New)
		if _, err := f.connector.Connect(t.Context(), ana, "item-1"); err != nil {
			t.Fatalf("first Connect() error = %v", err)
		}

		_, err := f.connector.Connect(t.Context(), bia, "item-1")

		if !errors.Is(err, connection.ErrAlreadyConnected) {
			t.Errorf("second Connect() error = %v, want %v", err, connection.ErrAlreadyConnected)
		}
		if diff := cmp.Diff([]string{"InstitutionConnected"}, f.dispatcher.Names()); diff != "" {
			t.Errorf("dispatched events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should pass on the refusal of the provider", func(t *testing.T) {
		f := newFixture(&memory.Provider{Named: "mock", Failure: institution.ErrItemNotFound}, uuid.New)

		if _, err := f.connector.Connect(t.Context(), ana, "item-1"); !errors.Is(err, institution.ErrItemNotFound) {
			t.Errorf("Connect() error = %v, want %v", err, institution.ErrItemNotFound)
		}
		if got := f.dispatcher.Names(); len(got) != 0 {
			t.Errorf("dispatched events = %v, want none", got)
		}
	})
}
