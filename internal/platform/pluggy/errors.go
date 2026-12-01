package pluggy

import (
	"errors"
	"fmt"
	"net/http"
)

// Sentinels of the Pluggy transport. Each bounded context translates them
// into its own errors with errors.Is; none of them crosses a domain port.
var (
	ErrUnauthorized    = errors.New("pluggy: unauthorized")
	ErrConsentRejected = errors.New("pluggy: consent rejected")
	ErrNotFound        = errors.New("pluggy: not found")
	ErrRateLimited     = errors.New("pluggy: rate limited")
	ErrUnavailable     = errors.New("pluggy: unavailable")
)

var errorsByStatus = map[int]error{
	http.StatusUnauthorized:    ErrUnauthorized,
	http.StatusForbidden:       ErrConsentRejected,
	http.StatusNotFound:        ErrNotFound,
	http.StatusTooManyRequests: ErrRateLimited,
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
