package fee_test

import (
	"errors"
	"math"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestChargingDisabled(t *testing.T) {
	for _, calculated := range []shared.Money{shared.BRL.Cents(0), shared.BRL.Cents(1), shared.BRL.Cents(10_000), shared.BRL.Cents(math.MaxInt64), shared.USD.Cents(500)} {
		t.Run("should owe nothing of "+calculated.String(), func(t *testing.T) {
			got := fee.ChargingDisabled{}.Due(calculated)
			if !got.IsZero() || got.Currency() != calculated.Currency() {
				t.Errorf("Due(%v) = %v, want zero in %v", calculated, got, calculated.Currency())
			}
		})
	}
	t.Run("should be called disabled", func(t *testing.T) {
		if got := (fee.ChargingDisabled{}).Code(); got != "disabled" {
			t.Errorf("Code() = %q, want disabled", got)
		}
	})
}

func TestChargingPolicyOf(t *testing.T) {
	t.Run("should know the disabled policy", func(t *testing.T) {
		if got, err := fee.ChargingPolicyOf("disabled"); err != nil || got != fee.ChargingPolicy(fee.ChargingDisabled{}) {
			t.Errorf("ChargingPolicyOf(disabled) = %v, %v, want ChargingDisabled", got, err)
		}
	})
	for _, code := range []string{"enabled", "on", "charged", ""} {
		t.Run("should know no policy that charges, such as "+code, func(t *testing.T) {
			if _, err := fee.ChargingPolicyOf(code); !errors.Is(err, fee.ErrChargingPolicy) {
				t.Errorf("ChargingPolicyOf(%q) error = %v, want ErrChargingPolicy", code, err)
			}
		})
	}
}
