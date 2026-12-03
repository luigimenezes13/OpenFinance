package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

type category struct {
	ID       uuid.UUID     `json:"id"`
	Name     string        `json:"name"`
	ParentID uuid.NullUUID `json:"parent_id"`
	Rules    []rule        `json:"rules"`
}

type rule struct {
	ID      uuid.UUID `json:"id"`
	Keyword string    `json:"keyword"`
}

func newCategory(c ledger.Category) category {
	rules := make([]rule, len(c.Rules)) // an empty list is [], not null
	for i, r := range c.Rules {
		rules[i] = rule(r)
	}
	return category{c.ID, c.Name, c.ParentID, rules}
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Name == "" {
		return badRequest("name é obrigatório")
	}
	parentID, err := parseParent(in.ParentID)
	if err != nil {
		return err
	}
	c, err := s.ledger.CreateCategory(r.Context(), userID, in.Name, parentID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, struct {
		ID       uuid.UUID     `json:"id"`
		UserID   uuid.UUID     `json:"user_id"`
		Name     string        `json:"name"`
		ParentID uuid.NullUUID `json:"parent_id"`
	}{c.ID, c.UserID, c.Name, c.ParentID})
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	categories, err := s.ledger.Categories(r.Context(), userID)
	if err != nil {
		return err
	}
	out := make([]category, len(categories))
	for i, c := range categories {
		out[i] = newCategory(c)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"categories": out})
}

func (s *Server) renameCategory(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da categoria")
	if err != nil {
		return err
	}
	name, err := decodeName(r)
	if err != nil {
		return err
	}
	c, err := s.ledger.RenameCategory(r.Context(), userID, id, name)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newCategory(c))
}

func (s *Server) moveCategory(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da categoria")
	if err != nil {
		return err
	}
	var in struct {
		ParentID *string `json:"parent_id"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	parentID, err := parseParent(in.ParentID)
	if err != nil {
		return err
	}
	c, err := s.ledger.MoveCategory(r.Context(), userID, id, parentID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newCategory(c))
}

func (s *Server) addRule(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da categoria")
	if err != nil {
		return err
	}
	var in struct {
		Keyword string `json:"keyword"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Keyword == "" {
		return badRequest("keyword é obrigatório")
	}
	c, err := s.ledger.AddRule(r.Context(), userID, id, in.Keyword)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, newCategory(c))
}

func (s *Server) removeRule(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da categoria")
	if err != nil {
		return err
	}
	ruleID, err := parseID(r.PathValue("rule"), "id da regra")
	if err != nil {
		return err
	}
	c, err := s.ledger.RemoveRule(r.Context(), userID, id, ruleID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newCategory(c))
}

// parseParent reads an optional parent. A nil s means the root.
func parseParent(s *string) (uuid.NullUUID, error) {
	if s == nil {
		return uuid.NullUUID{}, nil
	}
	id, err := parseID(*s, "parent_id")
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}
