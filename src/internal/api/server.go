// Package api serves the HTTP API: routes, JSON, errors and authentication.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

// Server answers the API requests. Each route is a method of it.
type Server struct {
	ledger    *ledger.Store
	users     *user.Store
	provider  ledger.Provider
	portfolio *Portfolio
	ping      func(context.Context) error
	log       *slog.Logger
}

// NewServer returns a Server that imports from provider, and uses ping to tell
// if the database is up. A nil portfolio turns the portfolio routes into
// ErrInvestmentsUnavailable.
func NewServer(l *ledger.Store, users *user.Store, provider ledger.Provider, portfolio *Portfolio, ping func(context.Context) error, log *slog.Logger) *Server {
	return &Server{ledger: l, users: users, provider: provider, portfolio: portfolio, ping: ping, log: log}
}

// Handler returns the routes of s. Browsers may call them from origins.
func (s *Server) Handler(origins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/me", s.auth(s.me))

	mux.HandleFunc("POST /v1/accounts", s.auth(s.createAccount))
	mux.HandleFunc("GET /v1/accounts", s.auth(s.listAccounts))
	mux.HandleFunc("GET /v1/accounts/{id}", s.auth(s.account))
	mux.HandleFunc("PATCH /v1/accounts/{id}", s.auth(s.renameAccount))

	mux.HandleFunc("POST /v1/categories", s.auth(s.createCategory))
	mux.HandleFunc("GET /v1/categories", s.auth(s.listCategories))
	mux.HandleFunc("PATCH /v1/categories/{id}", s.auth(s.renameCategory))
	mux.HandleFunc("PUT /v1/categories/{id}/parent", s.auth(s.moveCategory))
	mux.HandleFunc("POST /v1/categories/{id}/rules", s.auth(s.addRule))
	mux.HandleFunc("DELETE /v1/categories/{id}/rules/{rule}", s.auth(s.removeRule))

	mux.HandleFunc("POST /v1/transactions", s.auth(s.recordTransaction))
	mux.HandleFunc("GET /v1/transactions", s.auth(s.listTransactions))
	mux.HandleFunc("GET /v1/transactions/{id}", s.auth(s.transaction))
	mux.HandleFunc("POST /v1/transactions/import", s.auth(s.importTransactions))
	mux.HandleFunc("PUT /v1/transactions/{id}/category", s.auth(s.categorize))

	s.portfolioRoutes(mux)

	return s.recoverPanic(allowOrigins(origins, mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	type health struct {
		Database string `json:"database"`
		Status   string `json:"status"`
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.ping(ctx); err != nil {
		s.log.ErrorContext(ctx, "database unreachable", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, health{"unreachable", "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, health{"reachable", "healthy"})
}
