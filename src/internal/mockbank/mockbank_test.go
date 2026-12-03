package mockbank

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestTransactions(t *testing.T) {
	tests := []struct {
		name  string
		since time.Time
		want  []string
	}{
		{"all", time.Time{}, []string{"acc-tx-0", "acc-tx-1", "acc-tx-2", "acc-tx-3", "acc-tx-4"}},
		{"last two and a half days", time.Now().Add(-60 * time.Hour), []string{"acc-tx-0", "acc-tx-1"}},
		{"from now on", time.Now(), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs, err := Bank{}.Transactions(t.Context(), "acc", tt.since)
			if err != nil {
				t.Fatalf("Transactions(acc, %v) error = %v, want nil", tt.since, err)
			}
			var got []string
			for _, tx := range txs {
				got = append(got, tx.ID)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Transactions(acc, %v) ids (-want +got):\n%s", tt.since, diff)
			}
		})
	}
}

func TestBalanceIsTheSumOfTheTransactions(t *testing.T) {
	txs, err := Bank{}.Transactions(t.Context(), "acc", time.Time{})
	if err != nil {
		t.Fatalf("Transactions(acc) error = %v, want nil", err)
	}
	var want int64
	for _, tx := range txs {
		want += tx.Amount
	}
	b, err := Bank{}.Balance(t.Context(), "acc")
	if err != nil || b.Amount != want {
		t.Errorf("Balance(acc) = %d, %v, want %d, nil", b.Amount, err, want)
	}
}
