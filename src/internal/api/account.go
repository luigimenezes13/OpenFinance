package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

type account struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Kind        ledger.Kind     `json:"kind"`
	Balance     int64           `json:"balance"`
	Currency    ledger.Currency `json:"currency"`
	BalanceAsOf time.Time       `json:"balance_as_of"`
	Provider    *string         `json:"provider"`
}

func newAccount(a ledger.Account) account {
	return account{a.ID, a.Name, a.Kind, a.Balance, a.Currency, a.BalanceAsOf, orNull(a.Provider)}
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		Name     string          `json:"name"`
		Kind     ledger.Kind     `json:"kind"`
		Currency ledger.Currency `json:"currency"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Name == "" || in.Kind == "" || in.Currency == "" {
		return badRequest("name, kind e currency são obrigatórios")
	}
	a, err := s.ledger.CreateAccount(r.Context(), userID, in.Name, in.Kind, in.Currency)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, struct {
		ID       uuid.UUID       `json:"id"`
		UserID   uuid.UUID       `json:"user_id"`
		Name     string          `json:"name"`
		Kind     ledger.Kind     `json:"kind"`
		Balance  int64           `json:"balance"`
		Currency ledger.Currency `json:"currency"`
	}{a.ID, a.UserID, a.Name, a.Kind, a.Balance, a.Currency})
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	accounts, err := s.ledger.Accounts(r.Context(), userID)
	if err != nil {
		return err
	}
	out := make([]account, len(accounts)) // an empty list is [], not null
	for i, a := range accounts {
		out[i] = newAccount(a)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"accounts": out})
}

func (s *Server) account(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da conta")
	if err != nil {
		return err
	}
	a, err := s.ledger.Account(r.Context(), userID, id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newAccount(a))
}

func (s *Server) renameAccount(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da conta")
	if err != nil {
		return err
	}
	name, err := decodeName(r)
	if err != nil {
		return err
	}
	a, err := s.ledger.RenameAccount(r.Context(), userID, id, name)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newAccount(a))
}
