package pluggyprovider

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const centsDigits = 2

// centsFrom converts a Pluggy decimal into cents through its text, never
// through float64. More than two decimal places, an exponent or anything
// that is not a plain decimal is refused with errUntranslatable.
func centsFrom(amount json.Number) (int64, error) {
	unsigned, negative := strings.CutPrefix(amount.String(), "-")
	integer, fraction, hasPoint := strings.Cut(unsigned, ".")
	if integer == "" || len(fraction) > centsDigits || (hasPoint && fraction == "") {
		return 0, fmt.Errorf("amount %q: %w", amount, errUntranslatable)
	}

	padding := strings.Repeat("0", centsDigits-len(fraction))
	magnitude, err := strconv.ParseUint(integer+fraction+padding, 10, 63)
	if err != nil {
		return 0, fmt.Errorf("amount %q: %w", amount, errUntranslatable)
	}
	if negative {
		return -int64(magnitude), nil
	}
	return int64(magnitude), nil
}
