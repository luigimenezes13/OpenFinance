package api

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// writeJSON answers with v. It fails only before the first byte, so the caller
// can still write an error. A failed write means the client is gone.
func writeJSON(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body)
	return nil
}

// orNull returns nil for a zero value, which the API shows as null.
func orNull[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
