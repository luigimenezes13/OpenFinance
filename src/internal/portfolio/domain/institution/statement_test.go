package institution_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var (
	ana         = mustID(shared.NewInvestorID(uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01")))
	connectionA = mustID(connection.NewID(uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60")))
	holdingA    = mustID(holding.NewID(uuid.MustParse("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b50")))
	reportedAt  = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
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

func reported(status institution.ReportedStatus) institution.ReportedHolding {
	return institution.ReportedHolding{
		Reference: "cdb-1",
		Name:      "CDB Banco Mock",
		Kind:      holding.FixedIncome,
		Currency:  shared.BRL,
		Status:    status,
		AsOf:      reportedAt,
		Gross:     brl(105000),
		Net:       brl(104000),
		Taxes:     brl(1000),
	}
}

func contribution(reference string) institution.ReportedMovement {
	return institution.ReportedMovement{Reference: reference, Kind: holding.Contribution, Amount: brl(100000), OccurredAt: reportedAt.AddDate(0, -1, 0)}
}

func eventNames(h *holding.Holding) []string {
	var names []string
	for _, e := range h.RecordedEvents() {
		names = append(names, e.Name())
	}
	return names
}

func TestStatementOpen(t *testing.T) {
	t.Run("should open the holding the institution reported", func(t *testing.T) {
		statement := institution.Statement{Holding: reported(institution.StillHeld)}

		h, err := statement.Open(holdingA, ana, connectionA)

		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		m := h.Memento()
		if m.Reference != "cdb-1" || m.Name != "CDB Banco Mock" || m.Kind != holding.FixedIncome || m.Currency != shared.BRL || m.Connection != connectionA {
			t.Errorf("opened holding = %+v, want the reported one", m)
		}
	})
}

func TestStatementApplyTo(t *testing.T) {
	tests := []struct {
		name          string
		statement     institution.Statement
		wantNet       int64
		wantWithdrawn bool
		wantEvents    []string
	}{
		{
			"should record the position and register the movements of a holding still held",
			institution.Statement{Holding: reported(institution.StillHeld), Movements: []institution.ReportedMovement{contribution("mv-1"), contribution("mv-2")}},
			104000, false, []string{"PositionRecorded", "MovementRegistered", "MovementRegistered"},
		},
		{
			"should withdraw a holding withdrawn in full",
			institution.Statement{Holding: reported(institution.WithdrawnInFull)},
			0, true, []string{"PositionRecorded"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := tt.statement.Open(holdingA, ana, connectionA)
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}

			if err := tt.statement.ApplyTo(h); err != nil {
				t.Fatalf("ApplyTo() error = %v", err)
			}

			latest := h.Memento().LatestSnapshot
			if latest.Net().Cents() != tt.wantNet || h.IsWithdrawn() != tt.wantWithdrawn {
				t.Errorf("after ApplyTo: net %d, withdrawn %v, want %d, %v", latest.Net().Cents(), h.IsWithdrawn(), tt.wantNet, tt.wantWithdrawn)
			}
			if diff := cmp.Diff(tt.wantEvents, eventNames(h)); diff != "" {
				t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should refuse a holding without status", func(t *testing.T) {
		statement := institution.Statement{Holding: reported(institution.ReportedStatus{})}
		h, _ := statement.Open(holdingA, ana, connectionA)
		if err := statement.ApplyTo(h); !errors.Is(err, institution.ErrReportedStatus) {
			t.Errorf("ApplyTo() error = %v, want %v", err, institution.ErrReportedStatus)
		}
	})
	t.Run("should refuse an invalid movement", func(t *testing.T) {
		invalid := contribution("mv-1")
		invalid.Amount = brl(0)
		statement := institution.Statement{Holding: reported(institution.StillHeld), Movements: []institution.ReportedMovement{invalid}}
		h, _ := statement.Open(holdingA, ana, connectionA)
		if err := statement.ApplyTo(h); !errors.Is(err, holding.ErrMovementAmount) {
			t.Errorf("ApplyTo() error = %v, want %v", err, holding.ErrMovementAmount)
		}
	})
}
