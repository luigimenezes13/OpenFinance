package mockbank

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestCDIDailyRates(t *testing.T) {
	friday := shared.DateOf(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	tuesday := shared.DateOf(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	period, err := shared.NewDateRange(friday, tuesday)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("should publish 0.050788% on every weekday and nothing on the weekend", func(t *testing.T) {
		rates, err := CDI{}.DailyRates(t.Context(), period)
		if err != nil {
			t.Fatalf("DailyRates() error = %v", err)
		}
		var got []string
		rates.Each(func(r benchmark.DailyRate) { got = append(got, r.Day().String()+" "+r.Rate().String()) })
		want := []string{"2026-12-04 0.00050788", "2026-12-07 0.00050788", "2026-12-08 0.00050788"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("DailyRates() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should be the CDI", func(t *testing.T) {
		if got := (CDI{}).Name(); got != "CDI" {
			t.Errorf("Name() = %q, want CDI", got)
		}
	})
}
