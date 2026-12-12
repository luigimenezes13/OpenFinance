package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestHealth(t *testing.T) {
	tests := []struct {
		name       string
		ping       error
		wantStatus int
		wantBody   string
	}{
		{"database up", nil, 200, `{"database":"reachable","status":"healthy"}`},
		{"database down", errors.New("refused"), 503, `{"database":"unreachable","status":"unhealthy"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ping := func(context.Context) error { return tt.ping }
			s := NewServer(nil, nil, nil, nil, ping, slog.New(slog.DiscardHandler))

			w := httptest.NewRecorder()
			s.Handler(nil).ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))

			if w.Code != tt.wantStatus || w.Body.String() != tt.wantBody {
				t.Errorf("GET /healthz = %d %s, want %d %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
			if got, want := w.Header().Get("Content-Type"), "application/json; charset=utf-8"; got != want {
				t.Errorf("GET /healthz Content-Type = %q, want %q", got, want)
			}
		})
	}
}

func TestRecoverPanic(t *testing.T) {
	s := NewServer(nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler))
	h := s.recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	if w.Code != 500 || w.Body.Len() != 0 {
		t.Errorf("handler that panics = %d %q, want 500 with no body", w.Code, w.Body)
	}
}

func TestAllowOrigins(t *testing.T) {
	const app = "https://app.example.com"
	allowed := http.Header{
		"Vary":                         {"Origin"},
		"Access-Control-Allow-Origin":  {app},
		"Access-Control-Allow-Methods": {"GET, POST, PUT, PATCH, DELETE, OPTIONS"},
		"Access-Control-Allow-Headers": {"Authorization, Content-Type"},
		"Access-Control-Max-Age":       {"600"},
	}
	refused := http.Header{"Vary": {"Origin"}}

	tests := []struct {
		name       string
		origins    []string
		method     string
		origin     string
		wantStatus int
		wantHeader http.Header
	}{
		{"listed origin", []string{app}, "GET", app, 418, allowed},
		{"preflight from a listed origin", []string{app}, "OPTIONS", app, 204, allowed},
		{"preflight from another origin", []string{app}, "OPTIONS", "https://evil.example.com", 418, refused},
		{"another origin", []string{app}, "GET", "https://evil.example.com", 418, refused},
		{"no Origin header", []string{app}, "GET", "", 418, refused},
		{"empty list", nil, "GET", app, 418, refused},
		{"empty list and no Origin header", nil, "GET", "", 418, refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := allowOrigins(tt.origins, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTeapot)
			}))
			r := httptest.NewRequest(tt.method, "/", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}

			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("%s from %q = %d, want %d", tt.method, tt.origin, w.Code, tt.wantStatus)
			}
			if diff := cmp.Diff(tt.wantHeader, w.Header()); diff != "" {
				t.Errorf("%s from %q header mismatch (-want +got):\n%s", tt.method, tt.origin, diff)
			}
		})
	}
}
