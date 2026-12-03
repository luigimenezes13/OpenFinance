package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
)

type transaction struct {
	ID          uuid.UUID          `json:"id"`
	AccountID   uuid.UUID          `json:"account_id"`
	Amount      int64              `json:"amount"`
	Currency    ledger.Currency    `json:"currency"`
	OccurredAt  time.Time          `json:"occurred_at"`
	Description string             `json:"description"`
	Reconciled  bool               `json:"reconciled"`
	CategoryID  uuid.NullUUID      `json:"category_id"`
	AssignedBy  *ledger.AssignedBy `json:"assigned_by"`
	AssignedAt  *time.Time         `json:"assigned_at"`
	Provider    *string            `json:"provider"`
}

func newTransaction(t ledger.Transaction) transaction {
	return transaction{
		ID:          t.ID,
		AccountID:   t.AccountID,
		Amount:      t.Amount,
		Currency:    t.Currency,
		OccurredAt:  t.OccurredAt,
		Description: t.Description,
		Reconciled:  t.Reconciled,
		CategoryID:  t.CategoryID,
		AssignedBy:  orNull(t.AssignedBy),
		AssignedAt:  orNull(t.AssignedAt),
		Provider:    orNull(t.Provider),
	}
}

func (s *Server) recordTransaction(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		AccountID   string    `json:"account_id"`
		Amount      int64     `json:"amount"`
		OccurredAt  time.Time `json:"occurred_at"`
		Description string    `json:"description"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.AccountID == "" || in.OccurredAt.IsZero() || in.Description == "" {
		return badRequest("account_id, occurred_at e description são obrigatórios")
	}
	accountID, err := parseID(in.AccountID, "account_id")
	if err != nil {
		return err
	}
	t, err := s.ledger.RecordTransaction(r.Context(), userID, accountID, in.Amount, in.OccurredAt, in.Description)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, struct {
		ID          uuid.UUID       `json:"id"`
		UserID      uuid.UUID       `json:"user_id"`
		AccountID   uuid.UUID       `json:"account_id"`
		Amount      int64           `json:"amount"`
		Currency    ledger.Currency `json:"currency"`
		OccurredAt  time.Time       `json:"occurred_at"`
		Description string          `json:"description"`
	}{t.ID, t.UserID, t.AccountID, t.Amount, t.Currency, t.OccurredAt, t.Description})
}

func (s *Server) transaction(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da transação")
	if err != nil {
		return err
	}
	t, err := s.ledger.Transaction(r.Context(), userID, id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newTransaction(t))
}

func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	filter, page, err := parseList(r.URL.Query())
	if err != nil {
		return err
	}
	page, err = page.Resolve() // the answer shows the limit that was used
	if err != nil {
		return err
	}
	txs, err := s.ledger.Transactions(r.Context(), userID, filter, page)
	if err != nil {
		return err
	}
	out := make([]transaction, len(txs))
	for i, t := range txs {
		out[i] = newTransaction(t)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"limit": page.Limit, "offset": page.Offset, "transactions": out})
}

func (s *Server) categorize(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := parseID(r.PathValue("id"), "id da transação")
	if err != nil {
		return err
	}
	var in struct {
		CategoryID string            `json:"category_id"`
		AssignedBy ledger.AssignedBy `json:"assigned_by"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.CategoryID == "" {
		return badRequest("category_id é obrigatório")
	}
	categoryID, err := parseID(in.CategoryID, "category_id")
	if err != nil {
		return err
	}
	if in.AssignedBy == "" {
		in.AssignedBy = ledger.AssignedByUser
	}
	t, err := s.ledger.Categorize(r.Context(), userID, id, categoryID, in.AssignedBy)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		TransactionID uuid.UUID         `json:"transaction_id"`
		CategoryID    uuid.NullUUID     `json:"category_id"`
		AssignedBy    ledger.AssignedBy `json:"assigned_by"`
		AssignedAt    time.Time         `json:"assigned_at"`
	}{t.ID, t.CategoryID, t.AssignedBy, t.AssignedAt})
}

func (s *Server) importTransactions(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		AccountID string    `json:"account_id"`
		Since     time.Time `json:"since"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.AccountID == "" {
		return badRequest("account_id é obrigatório")
	}
	accountID, err := parseID(in.AccountID, "account_id")
	if err != nil {
		return err
	}
	res, err := s.ledger.Import(r.Context(), s.provider, userID, accountID, in.Since)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(res.Transactions))
	for i, t := range res.Transactions {
		ids[i] = t.ID
	}
	return writeJSON(w, http.StatusCreated, struct {
		AccountID      uuid.UUID       `json:"account_id"`
		Provider       string          `json:"provider"`
		TransactionIDs []uuid.UUID     `json:"transaction_ids"`
		ImportedCount  int             `json:"imported_count"`
		Balance        int64           `json:"balance"`
		Currency       ledger.Currency `json:"currency"`
		BalanceApplied bool            `json:"balance_applied"`
	}{accountID, s.provider.Name(), ids, len(ids), res.Balance.Amount, res.Balance.Currency, res.BalanceApplied})
}

// parseList reads the filter and the page of a list. A blank value is the same
// as no value.
func parseList(q url.Values) (ledger.Filter, ledger.Page, error) {
	var f ledger.Filter
	var p ledger.Page
	var err error
	if f.AccountID, err = queryID(q, "account_id"); err != nil {
		return f, p, err
	}
	if f.CategoryID, err = queryID(q, "category_id"); err != nil {
		return f, p, err
	}
	if f.From, err = queryTime(q, "from"); err != nil {
		return f, p, err
	}
	if f.To, err = queryTime(q, "to"); err != nil {
		return f, p, err
	}
	if p.Limit, err = queryInt(q, "limit"); err != nil {
		return f, p, err
	}
	p.Offset, err = queryInt(q, "offset")
	return f, p, err
}

func queryID(q url.Values, name string) (uuid.NullUUID, error) {
	s := strings.TrimSpace(q.Get(name))
	if s == "" {
		return uuid.NullUUID{}, nil
	}
	id, err := parseID(s, name)
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}

func queryTime(q url.Values, name string) (time.Time, error) {
	s := strings.TrimSpace(q.Get(name))
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, badRequest(name + " precisa estar em RFC 3339 (ex: 2026-08-01T00:00:00Z)")
	}
	return t, nil
}

func queryInt(q url.Values, name string) (int, error) {
	s := strings.TrimSpace(q.Get(name))
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, badRequest(name + " precisa ser um número inteiro")
	}
	return n, nil
}
