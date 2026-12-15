package pluggy

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

const centsPlaces = 2

// roundedCents converts an investment value, which Pluggy may send with more
// than two decimal places because it comes from a quantity of quotas times a
// quota price. It rounds half to even on the text, never through a float, so
// rounding many values does not drift the total in one direction. A value with
// at most two places is the same as cents.
func roundedCents(n json.Number) (int64, error) {
	unsigned, negative := strings.CutPrefix(n.String(), "-")
	whole, fraction, _ := strings.Cut(unsigned, ".")
	if len(fraction) <= centsPlaces {
		return cents(n)
	}
	kept, dropped := fraction[:centsPlaces], fraction[centsPlaces:]
	if strings.Trim(whole+dropped, "0123456789") != "" {
		return 0, fmt.Errorf("invalid amount %q", n)
	}
	magnitude, err := cents(json.Number(whole + "." + kept))
	step := roundingStep(kept[centsPlaces-1], dropped)
	if err != nil || magnitude > math.MaxInt64-step {
		return 0, fmt.Errorf("invalid amount %q", n)
	}
	return withSign(magnitude+step, negative), nil
}

func roundingStep(lastKept byte, dropped string) int64 {
	if roundsAwayFromZero(lastKept, dropped) {
		return 1
	}
	return 0
}

func roundsAwayFromZero(lastKept byte, dropped string) bool {
	first, rest := dropped[0], strings.TrimRight(dropped[1:], "0")
	if first != '5' {
		return first > '5'
	}
	if rest != "" {
		return true
	}
	return (lastKept-'0')%2 == 1
}

func withSign(magnitude int64, negative bool) int64 {
	if negative {
		return -magnitude
	}
	return magnitude
}
