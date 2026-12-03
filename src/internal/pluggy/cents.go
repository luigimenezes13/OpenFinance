package pluggy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// cents converts a decimal through its text, and never through a float. It
// refuses a third decimal place and an exponent instead of rounding.
func cents(n json.Number) (int64, error) {
	s, negative := strings.CutPrefix(n.String(), "-")
	whole, fraction, point := strings.Cut(s, ".")
	if whole == "" || len(fraction) > 2 || point && fraction == "" {
		return 0, fmt.Errorf("invalid amount %q", n)
	}
	// ParseUint also refuses a second sign, which ParseInt would accept.
	v, err := strconv.ParseUint(whole+fraction+"00"[len(fraction):], 10, 63)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", n)
	}
	if negative {
		return -int64(v), nil
	}
	return int64(v), nil
}
