// Package api serves the HTTP API: routes, JSON, errors and authentication.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Server answers the API requests. Each route is a method of it.
type Server struct {
	ping func(context.Context) error
	log  *slog.Logger
}

// NewServer returns a Server that uses ping to tell if the database is up.
func NewServer(ping func(context.Context) error, log *slog.Logger) *Server {
	return &Server{ping: ping, log: log}
}

// Handler returns the routes of s. Browsers may call them from origins.
func (s *Server) Handler(origins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)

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
