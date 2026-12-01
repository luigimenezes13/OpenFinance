package pluggyprovider

import "encoding/json"

// centsFrom converts a Pluggy decimal into cents through its text, never
// through float64. More than two decimal places, an exponent or anything
// that is not a plain decimal is refused with errUntranslatable.
func centsFrom(amount json.Number) (int64, error) {
	// TODO LUIGI: work on amount.String(). Split the sign off, then split
	// integer and fraction with strings.Cut(text, "."). Refuse with an error
	// wrapping errUntranslatable (fmt.Errorf("...%q: %w", text, errUntranslatable))
	// when the text is empty, has an exponent, has more than two fraction
	// digits or is not made of digits. Pad the fraction to two digits
	// ("5" becomes "50"), parse both parts with strconv.ParseInt and return
	// integer*100 + fraction with the sign applied.
	// Guided by TestCentsFrom in amount_test.go.
	return 0, nil
}
