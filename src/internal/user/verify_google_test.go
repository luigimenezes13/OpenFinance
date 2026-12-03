//go:build !devauth

package user

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/api/idtoken"
)

func TestNewVerifierRequiresClientID(t *testing.T) {
	for _, clientID := range []string{"", "  "} {
		if _, err := NewVerifier(clientID, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("NewVerifier(%q) error = nil, want an error", clientID)
		}
	}
}

func TestGoogleVerifier(t *testing.T) {
	tests := []struct {
		name   string
		claims map[string]any
		want   Identity
	}{
		{
			name: "all claims",
			claims: map[string]any{
				"email": "ana@example.com", "email_verified": true, "name": "Ana", "picture": "https://example.com/a.png",
			},
			want: Identity{Subject: "sub", Email: "ana@example.com", EmailVerified: true, Name: "Ana", AvatarURL: "https://example.com/a.png"},
		},
		{"verified as text", map[string]any{"email_verified": "true"}, Identity{Subject: "sub", EmailVerified: true}},
		{"not verified", map[string]any{"email_verified": false}, Identity{Subject: "sub"}},
		{"not verified as text", map[string]any{"email_verified": "false"}, Identity{Subject: "sub"}},
		{"verified as number", map[string]any{"email_verified": 1.0}, Identity{Subject: "sub"}},
		{"no claims", nil, Identity{Subject: "sub"}},
		{"claim of another type", map[string]any{"email": 1.0}, Identity{Subject: "sub"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verify := googleVerifier("client-id", func(_ context.Context, token, audience string) (*idtoken.Payload, error) {
				if token != "token" || audience != "client-id" {
					t.Errorf("validate(%q, %q), want token and client-id", token, audience)
				}
				return &idtoken.Payload{Subject: "sub", Claims: tt.claims}, nil
			})

			got, err := verify(t.Context(), "token")
			if err != nil {
				t.Fatalf("verify(%v) error = %v, want nil", tt.claims, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("verify(%v) mismatch (-want +got):\n%s", tt.claims, diff)
			}
		})
	}
}

func TestGoogleVerifierRefuses(t *testing.T) {
	tests := []struct {
		err  error
		want error
	}{
		{errors.New("idtoken: token expired: now=2, expires=1"), ErrTokenExpired},
		{errors.New("Token EXPIRED"), ErrTokenExpired},
		{errors.New("idtoken: invalid signature"), ErrInvalidToken},
		{errors.New("idtoken: audience provided does not match aud claim in the JWT"), ErrInvalidToken},
		{errors.New("something new"), ErrInvalidToken},
	}
	for _, tt := range tests {
		verify := googleVerifier("client-id", func(context.Context, string, string) (*idtoken.Payload, error) {
			return nil, tt.err
		})
		if _, err := verify(t.Context(), "token"); err != tt.want {
			t.Errorf("verify() after %q error = %v, want %v", tt.err, err, tt.want)
		}
	}
}
