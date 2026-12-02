package pluggyprovider

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCentsFrom(t *testing.T) {
	t.Parallel()

	accepted := []struct {
		name   string
		amount json.Number
		cents  int64
	}{
		{name: "should read an integer as whole reais", amount: "1500", cents: 150000},
		{name: "should pad a single decimal place", amount: "75.5", cents: 7550},
		{name: "should keep the sign of a negative amount", amount: "-42.31", cents: -4231},
		{name: "should read two decimal places exactly", amount: "10.00", cents: 1000},
		{name: "should read an amount below one real", amount: "0.07", cents: 7},
	}

	for _, testCase := range accepted {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cents, err := centsFrom(testCase.amount)

			require.NoError(t, err)
			assert.Equal(t, testCase.cents, cents)
		})
	}

	refused := []struct {
		name   string
		amount json.Number
	}{
		{name: "should refuse more than two decimal places instead of rounding", amount: "0.001"},
		{name: "should refuse an exponent", amount: "1e3"},
		{name: "should refuse an empty amount", amount: ""},
		{name: "should refuse text that is not a decimal", amount: "12,50"},
	}

	for _, testCase := range refused {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := centsFrom(testCase.amount)

			require.ErrorIs(t, err, errUntranslatable)
		})
	}
}

func TestCentsFromSignAndDigits(t *testing.T) {
	t.Parallel()

	t.Run("should keep the sign of a negative amount below one real", func(t *testing.T) {
		t.Parallel()

		cents, err := centsFrom("-0.50")

		require.NoError(t, err)
		assert.Equal(t, int64(-50), cents)
	})

	for _, amount := range []json.Number{"--5", "+5", "1.-5", "1.+5", ".5", "5.", "-", "1_000", "1.2.3", "92233720368547758.08"} {
		t.Run("should refuse "+amount.String(), func(t *testing.T) {
			t.Parallel()

			_, err := centsFrom(amount)

			require.ErrorIs(t, err, errUntranslatable)
		})
	}
}
