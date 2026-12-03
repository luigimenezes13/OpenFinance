//go:build devauth

package user

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDevVerifier(t *testing.T) {
	verify, err := NewVerifier("", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewVerifier() error = %v, want nil", err)
	}

	got, err := verify(t.Context(), "Ana@example.com")
	if err != nil {
		t.Fatalf("verify() error = %v, want nil", err)
	}
	want := Identity{
		Subject:       "devauth:Ana@example.com",
		Email:         "Ana@example.com",
		EmailVerified: true,
		Name:          "Ana",
		AvatarURL:     "https://example.com/avatars/Ana.png",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("verify() mismatch (-want +got):\n%s", diff)
	}

	if _, err := verify(t.Context(), "eyJhbGciOiJSUzI1NiJ9"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("verify(a real token) error = %v, want %v", err, ErrInvalidToken)
	}
}
