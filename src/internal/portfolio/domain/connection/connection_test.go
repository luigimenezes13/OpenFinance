package connection_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	connectedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ana         = investor(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01"))
	bia         = investor(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a02"))
	connectionA = connectionID(uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60"))
)

func investor(value uuid.UUID) shared.InvestorID {
	id, err := shared.NewInvestorID(value)
	if err != nil {
		panic(err)
	}
	return id
}

func connectionID(value uuid.UUID) connection.ID {
	id, err := connection.NewID(value)
	if err != nil {
		panic(err)
	}
	return id
}

func open(t *testing.T) *connection.Connection {
	t.Helper()
	c, err := connection.Open(connectionA, ana, "mock", "item-1", "Banco Mock", connectedAt)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return c
}

func TestOpen(t *testing.T) {
	tests := []struct {
		name            string
		id              connection.ID
		investor        shared.InvestorID
		provider        string
		itemReference   string
		institutionName string
		wantErr         error
	}{
		{"should open a connection", connectionA, ana, "mock", " item-1 ", "Banco Mock", nil},
		{"should refuse an empty item reference", connectionA, ana, "mock", "  ", "Banco Mock", connection.ErrItemReference},
		{"should refuse an empty provider", connectionA, ana, "", "item-1", "Banco Mock", connection.ErrProvider},
		{"should refuse an empty institution name", connectionA, ana, "mock", "item-1", " ", connection.ErrInstitutionName},
		{"should refuse a connection without id", connection.ID{}, ana, "mock", "item-1", "Banco Mock", shared.ErrIdentity},
		{"should refuse a connection without investor", connectionA, shared.InvestorID{}, "mock", "item-1", "Banco Mock", shared.ErrIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := connection.Open(tt.id, tt.investor, tt.provider, tt.itemReference, tt.institutionName, connectedAt)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Open() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestOpenRecordsInstitutionConnected(t *testing.T) {
	t.Run("should record that the institution was connected", func(t *testing.T) {
		c := open(t)

		recorded := c.RecordedEvents()

		if len(recorded) != 1 {
			t.Fatalf("RecordedEvents() = %v, want one event", recorded)
		}
		event, ok := recorded[0].(connection.InstitutionConnected)
		if !ok {
			t.Fatalf("RecordedEvents()[0] = %T, want InstitutionConnected", recorded[0])
		}
		if event.Name() != "InstitutionConnected" || event.Connection() != connectionA || event.Investor() != ana {
			t.Errorf("InstitutionConnected = %s of %v by %v, want InstitutionConnected of %v by %v", event.Name(), event.Connection(), event.Investor(), connectionA, ana)
		}
		got := []string{event.Provider(), event.InstitutionName(), event.OccurredAt().String()}
		want := []string{"mock", "Banco Mock", connectedAt.String()}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("InstitutionConnected mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should publish each event once", func(t *testing.T) {
		c := open(t)
		c.RecordedEvents()

		if got := c.RecordedEvents(); len(got) != 0 {
			t.Errorf("second RecordedEvents() = %v, want none", got)
		}
	})
}

func TestMarkSynchronized(t *testing.T) {
	later := connectedAt.Add(48 * time.Hour)
	tests := []struct {
		name  string
		marks []time.Time
		want  time.Time
	}{
		{"should start never synchronized", nil, time.Time{}},
		{"should move to the synchronization", []time.Time{later}, later},
		{"should never move back", []time.Time{later, connectedAt}, later},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := open(t)
			for _, at := range tt.marks {
				c.MarkSynchronized(at)
			}
			if got := c.Memento().LastSynchronizedAt; !got.Equal(tt.want) {
				t.Errorf("LastSynchronizedAt = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMovementsSince(t *testing.T) {
	tests := []struct {
		name  string
		marks []time.Time
		want  time.Time
	}{
		{"should ask for every movement before the first synchronization", nil, time.Time{}},
		{"should ask from the start of the day of the last synchronization", []time.Time{time.Date(2026, 12, 3, 18, 30, 0, 0, time.UTC)}, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := open(t)
			for _, at := range tt.marks {
				c.MarkSynchronized(at)
			}
			if got := c.MovementsSince(); !got.Equal(tt.want) {
				t.Errorf("MovementsSince() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBelongsTo(t *testing.T) {
	tests := []struct {
		name     string
		investor shared.InvestorID
		want     bool
	}{
		{"should belong to the investor who opened it", ana, true},
		{"should not belong to another investor", bia, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := open(t).BelongsTo(tt.investor); got != tt.want {
				t.Errorf("BelongsTo(%v) = %v, want %v", tt.investor, got, tt.want)
			}
		})
	}
}

func TestIsServedBy(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		want     bool
	}{
		{"should be served by the provider that opened it", "mock", true},
		{"should not be served by another provider", "pluggy", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := open(t).IsServedBy(tt.provider); got != tt.want {
				t.Errorf("IsServedBy(%q) = %v, want %v", tt.provider, got, tt.want)
			}
		})
	}
}

func TestMemento(t *testing.T) {
	t.Run("should come back the same from its memento", func(t *testing.T) {
		c := open(t)
		c.MarkSynchronized(connectedAt.Add(time.Hour))

		want := c.Memento()
		got := connection.FromMemento(want).Memento()

		if diff := cmp.Diff(want, got, cmp.AllowUnexported(connection.ID{}, shared.InvestorID{})); diff != "" {
			t.Errorf("FromMemento(Memento()) mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should keep the item reference without spaces", func(t *testing.T) {
		c, _ := connection.Open(connectionA, ana, "mock", " item-1 ", "Banco Mock", connectedAt)
		if got := c.ItemReference(); got != "item-1" {
			t.Errorf("ItemReference() = %q, want %q", got, "item-1")
		}
	})
	t.Run("should not bring back events from a memento", func(t *testing.T) {
		c := connection.FromMemento(open(t).Memento())
		if got := c.RecordedEvents(); len(got) != 0 {
			t.Errorf("RecordedEvents() = %v, want none", got)
		}
	})
}

func TestConnectionsInstitutionOf(t *testing.T) {
	other := connectionID(uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f61"))
	connections := connection.NewConnections(open(t))
	tests := []struct {
		name string
		id   connection.ID
		want string
	}{
		{"should name the institution of a known connection", connectionA, "Banco Mock"},
		{"should name nothing for an unknown connection", other, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := connections.InstitutionOf(tt.id); got != tt.want {
				t.Errorf("InstitutionOf(%v) = %q, want %q", tt.id, got, tt.want)
			}
		})
	}
}
