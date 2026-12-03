package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// auth signs the user in before h runs, and answers the errors of both.
func (s *Server) auth(h func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid_token", "credencial ausente ou mal formada")
			return
		}
		userID, err := s.users.SignIn(r.Context(), token)
		if err == nil {
			err = h(w, r, userID)
		}
		if err != nil {
			s.fail(w, r, err)
		}
	}
}

func bearerToken(header string) (string, bool) {
	scheme, token, _ := strings.Cut(strings.TrimSpace(header), " ")
	token = strings.TrimSpace(token)
	return token, strings.EqualFold(scheme, "bearer") && token != ""
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	u, err := s.users.User(r.Context(), userID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		UserID       uuid.UUID `json:"user_id"`
		Email        string    `json:"email"`
		Name         string    `json:"name"`
		AvatarURL    *string   `json:"avatar_url"`
		RegisteredAt time.Time `json:"registered_at"`
	}{u.ID, u.Email, u.Name, orNull(u.AvatarURL), u.RegisteredAt})
}
