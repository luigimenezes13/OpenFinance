//go:build devauth

package user

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// NewVerifier returns a Verifier that takes any e-mail as a token. It exists
// only in binaries built with the devauth tag.
func NewVerifier(_ string, log *slog.Logger) (Verifier, error) {
	log.Warn("fake authentication is on: any e-mail is a valid token")
	return func(ctx context.Context, token string) (Identity, error) {
		name, _, ok := strings.Cut(token, "@")
		if !ok {
			return Identity{}, fmt.Errorf("devauth: use um e-mail como token: %w", ErrInvalidToken)
		}
		log.WarnContext(ctx, "fake authentication used", "email", token)
		return Identity{
			Subject:       "devauth:" + token,
			Email:         token,
			EmailVerified: true,
			Name:          name,
			AvatarURL:     "https://example.com/avatars/" + name + ".png",
		}, nil
	}, nil
}
