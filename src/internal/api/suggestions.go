package api

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/acceptsuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/declinesuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/listsuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	recipient "github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// Suggestions are the use cases of the suggestions the agents make. Answering
// a suggestion records the answer and executes nothing.
type Suggestions struct {
	Lister   *listsuggestions.Lister
	Acceptor *acceptsuggestion.Acceptor
	Decliner *declinesuggestion.Decliner
}

// WithSuggestions serves the suggestions of the agents through s.
func (s *Server) WithSuggestions(suggestions *Suggestions) *Server {
	s.suggestions = suggestions
	return s
}

type recipientHandler func(w http.ResponseWriter, r *http.Request, to recipient.ID) error

type answer func(ctx context.Context, id suggestion.ID, by recipient.ID) (view.Suggestion, error)

func (s *Server) suggestionRoutes(mux *http.ServeMux) {
	routes := map[string]recipientHandler{
		"GET /v1/suggestions":                  s.listSuggestions,
		"POST /v1/suggestions/{id}/acceptance": s.answeringWith(s.accept),
		"POST /v1/suggestions/{id}/refusal":    s.answeringWith(s.decline),
	}
	for pattern, h := range routes {
		mux.HandleFunc(pattern, s.auth(s.asRecipient(h)))
	}
}

func (s *Server) asRecipient(h recipientHandler) func(http.ResponseWriter, *http.Request, uuid.UUID) error {
	return func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		to, err := recipient.NewID(userID)
		if err != nil {
			return err
		}
		return h(w, r, to)
	}
}

func (s *Server) listSuggestions(w http.ResponseWriter, r *http.Request, to recipient.ID) error {
	listed, err := s.suggestions.Lister.List(r.Context(), to, r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	suggestions := make([]suggestionJSON, 0, len(listed))
	for _, v := range listed {
		suggestions = append(suggestions, newSuggestionJSON(v))
	}
	return writeJSON(w, http.StatusOK, struct {
		Suggestions []suggestionJSON `json:"suggestions"`
	}{suggestions})
}

func (s *Server) accept(ctx context.Context, id suggestion.ID, by recipient.ID) (view.Suggestion, error) {
	return s.suggestions.Acceptor.Accept(ctx, id, by)
}

func (s *Server) decline(ctx context.Context, id suggestion.ID, by recipient.ID) (view.Suggestion, error) {
	return s.suggestions.Decliner.Decline(ctx, id, by)
}

func (s *Server) answeringWith(given answer) recipientHandler {
	return func(w http.ResponseWriter, r *http.Request, by recipient.ID) error {
		raw, err := parseID(r.PathValue("id"), "id")
		if err != nil {
			return err
		}
		id, err := suggestion.NewID(raw)
		if err != nil {
			return err
		}
		answered, err := given(r.Context(), id, by)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, newSuggestionJSON(answered))
	}
}

type checkedPointJSON struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type rationaleJSON struct {
	Text          string             `json:"text"`
	CheckedPoints []checkedPointJSON `json:"checked_points"`
}

type originJSON struct {
	EventID    string    `json:"event_id"`
	EventName  string    `json:"event_name"`
	OccurredAt time.Time `json:"occurred_at"`
}

type suggestionJSON struct {
	ID          string        `json:"id"`
	Agent       string        `json:"agent"`
	Nature      string        `json:"nature"`
	Action      string        `json:"action"`
	Rationale   rationaleJSON `json:"rationale"`
	Origin      originJSON    `json:"origin"`
	Status      string        `json:"status"`
	SuggestedAt time.Time     `json:"suggested_at"`
	ExpiresAt   time.Time     `json:"expires_at"`
	AnsweredAt  *time.Time    `json:"answered_at"`
}

func newSuggestionJSON(v view.Suggestion) suggestionJSON {
	points := make([]checkedPointJSON, 0, len(v.CheckedPoints))
	for _, p := range v.CheckedPoints {
		points = append(points, checkedPointJSON{p.Label, p.Value})
	}
	return suggestionJSON{
		ID:          v.ID,
		Agent:       v.Agent,
		Nature:      v.Nature,
		Action:      v.Action,
		Rationale:   rationaleJSON{v.Rationale, points},
		Origin:      originJSON{v.Origin.EventID, v.Origin.EventName, v.Origin.OccurredAt},
		Status:      v.Status,
		SuggestedAt: v.SuggestedAt,
		ExpiresAt:   v.ExpiresAt,
		AnsweredAt:  orNull(v.AnsweredAt),
	}
}
