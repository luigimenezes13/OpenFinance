//go:build !devauth

package user

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/api/idtoken"
)

// NewVerifier returns a Verifier of Google ID tokens issued to clientID.
func NewVerifier(clientID string, _ *slog.Logger) (Verifier, error) {
	// Without an audience Google tokens of any other application would pass.
	if strings.TrimSpace(clientID) == "" {
		return nil, errors.New("google client id is required")
	}
	return googleVerifier(clientID, idtoken.Validate), nil
}

func googleVerifier(clientID string, validate func(ctx context.Context, token, audience string) (*idtoken.Payload, error)) Verifier {
	return func(ctx context.Context, token string) (Identity, error) {
		p, err := validate(ctx, token, clientID)
		if err != nil {
			return Identity{}, googleError(err)
		}
		email, _ := p.Claims["email"].(string)
		name, _ := p.Claims["name"].(string)
		picture, _ := p.Claims["picture"].(string)
		return Identity{
			Subject:       p.Subject,
			Email:         email,
			EmailVerified: p.Claims["email_verified"] == true || p.Claims["email_verified"] == "true",
			Name:          name,
			AvatarURL:     picture,
		}, nil
	}
}

// googleError reads the text because idtoken has no error value for a token
// that expired.
func googleError(err error) error {
	if strings.Contains(strings.ToLower(err.Error()), "expired") {
		return ErrTokenExpired
	}
	return ErrInvalidToken
}
