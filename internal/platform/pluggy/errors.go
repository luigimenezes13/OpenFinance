package pluggy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Sentinels of the Pluggy transport. Each bounded context translates them
// into its own errors with errors.Is; none of them crosses a domain port.
var (
	ErrUnauthorized    = errors.New("pluggy: unauthorized")
	ErrConsentRejected = errors.New("pluggy: consent rejected")
	ErrForbidden       = errors.New("pluggy: forbidden")
	ErrNotFound        = errors.New("pluggy: not found")
	ErrRateLimited     = errors.New("pluggy: rate limited")
	ErrUnavailable     = errors.New("pluggy: unavailable")
)

var errorsByStatus = map[int]error{
	http.StatusUnauthorized:    ErrUnauthorized,
	http.StatusNotFound:        ErrNotFound,
	http.StatusTooManyRequests: ErrRateLimited,
}

var forbiddenByCode = map[string]error{
	"API_KEY_MISSING_OR_INVALID": ErrUnauthorized,
	"BALANCE_CONSENT_ERROR":      ErrConsentRejected,
}

// classifyForbidden reads the code in the body because Pluggy answers 403 for
// unrelated reasons: a refused apiKey, a rejected consent, a blocked IP
// address. Only a code known to be about consent may send the user back to
// reconnect the bank.
func classifyForbidden(raw []byte) error {
	var refusal errorResponse
	if err := json.Unmarshal(raw, &refusal); err != nil {
		return fmt.Errorf("%w: unreadable body", ErrForbidden)
	}
	if sentinel, known := forbiddenByCode[refusal.CodeDescription]; known {
		return sentinel
	}
	return fmt.Errorf("%w: code %q", ErrForbidden, refusal.CodeDescription)
}

func classifyStatus(statusCode int) error {
	if statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices {
		return nil
	}
	if sentinel, known := errorsByStatus[statusCode]; known {
		return sentinel
	}
	if statusCode >= http.StatusInternalServerError {
		return fmt.Errorf("%w: status %d", ErrUnavailable, statusCode)
	}
	return fmt.Errorf("pluggy: unexpected status %d", statusCode)
}
