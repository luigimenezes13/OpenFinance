package listconnections_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listconnections"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestList(t *testing.T) {
	ana, _ := shared.NewInvestorID(uuid.New())
	bia, _ := shared.NewInvestorID(uuid.New())
	connections := &memory.Connections{}
	add := func(investor shared.InvestorID, item string) {
		id, _ := connection.NewID(uuid.New())
		c, err := connection.Open(id, investor, "mock", item, "Banco Mock", time.Now())
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		if err := connections.Add(t.Context(), c); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	}
	add(ana, "item-1")
	add(bia, "item-2")
	add(ana, "item-3")
	lister := listconnections.New(connections)

	tests := []struct {
		name     string
		investor shared.InvestorID
		want     []string
	}{
		{"should list only the connections of the investor", ana, []string{"item-1", "item-3"}},
		{"should list none for an investor without connections", mustInvestor(t), []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listed, err := lister.List(t.Context(), tt.investor)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			got := []string{}
			for _, c := range listed {
				got = append(got, c.ItemReference)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("List() items mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func mustInvestor(t *testing.T) shared.InvestorID {
	t.Helper()
	id, err := shared.NewInvestorID(uuid.New())
	if err != nil {
		t.Fatalf("NewInvestorID() error = %v", err)
	}
	return id
}
