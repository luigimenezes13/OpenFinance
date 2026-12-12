package mockbank

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
)

func TestInvestmentsHoldings(t *testing.T) {
	t.Run("should report the same three holdings for every item", func(t *testing.T) {
		reported, err := Investments{}.Holdings(t.Context(), "item")
		if err != nil {
			t.Fatalf("Holdings(item) error = %v", err)
		}
		type summary struct {
			Reference, Kind, Currency string
			Net                       int64
			StillHeld                 bool
		}
		var got []summary
		for _, h := range reported {
			got = append(got, summary{h.Reference, h.Kind.Code(), h.Currency.Code(), h.Net.Cents(), h.Status == institution.StillHeld})
		}
		want := []summary{
			{"item-cdb", "fixed_income", "BRL", 104210, true},
			{"item-fund", "mutual_fund", "BRL", 51380, true},
			{"item-etf", "etf", "BRL", 31475, true},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Holdings(item) mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should name the institution", func(t *testing.T) {
		got, err := Investments{}.Institution(t.Context(), "item")
		if err != nil || got.Name != "Banco Mock" {
			t.Errorf("Institution(item) = %+v, %v, want Banco Mock", got, err)
		}
	})
}

func TestInvestmentsMovements(t *testing.T) {
	tests := []struct {
		name      string
		reference string
		since     time.Time
		want      []string
	}{
		{"should report the contribution of a holding", "item-cdb", time.Time{}, []string{"item-cdb-contribution"}},
		{"should report nothing since after the contribution", "item-cdb", time.Now(), nil},
		{"should report nothing for a holding it does not have", "item-crypto", time.Time{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			movements, err := Investments{}.Movements(t.Context(), tt.reference, tt.since)
			if err != nil {
				t.Fatalf("Movements(%s) error = %v", tt.reference, err)
			}
			var got []string
			for _, m := range movements {
				got = append(got, m.Reference)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Movements(%s) mismatch (-want +got):\n%s", tt.reference, diff)
			}
		})
	}
}
