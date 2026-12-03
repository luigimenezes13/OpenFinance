package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
)

// decode reads the body into v. It accepts fields that v does not have.
func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return badRequest("o corpo precisa ser um JSON com os campos no tipo certo")
	}
	return nil
}

// decodeName reads a body that has only a name.
func decodeName(r *http.Request) (string, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		return "", err
	}
	if in.Name == "" {
		return "", badRequest("name é obrigatório")
	}
	return in.Name, nil
}

// parseID reads an id. The field is how the message of the error calls it.
func parseID(s, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, badRequest(field + " não é um uuid válido")
	}
	return id, nil
}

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
