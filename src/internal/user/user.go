// Package user keeps the people who sign in and checks their tokens.
package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The text of these errors is part of the API.
var (
	ErrInvalidToken     = errors.New("identity: invalid token")
	ErrTokenExpired     = errors.New("identity: token expired")
	ErrEmailNotVerified = errors.New("identity: email not verified by provider")
	ErrEmail            = errors.New("identity: invalid email")
	ErrExternalIdentity = errors.New("identity: invalid external identity")
)

// User is a person who signed in at least once. AvatarURL may be empty.
type User struct {
	ID           uuid.UUID
	Email        string
	Name         string
	AvatarURL    string
	RegisteredAt time.Time
}

// Identity is what a verified token says about its owner.
type Identity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	AvatarURL     string
}

// Verifier checks a token. It returns ErrInvalidToken or ErrTokenExpired when
// the token is refused.
type Verifier func(ctx context.Context, token string) (Identity, error)

// Store reads and writes users.
type Store struct {
	db     *sql.DB
	verify Verifier
}

// NewStore returns a Store that signs users in with verify.
func NewStore(db *sql.DB, verify Verifier) *Store {
	return &Store{db: db, verify: verify}
}

// SignIn returns the id of the owner of token. It registers the user on the
// first access and follows later changes of e-mail, name and avatar.
func (s *Store) SignIn(ctx context.Context, token string) (uuid.UUID, error) {
	identity, err := s.verify(ctx, token)
	if err != nil {
		return uuid.Nil, err
	}
	u, err := newUser(identity)
	if err != nil {
		return uuid.Nil, err
	}

	// Most requests end here, without a write.
	var id uuid.UUID
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM users
		WHERE external_provider = 'google' AND external_subject = $1
			AND email = $2 AND name = $3 AND avatar_url = $4`,
		identity.Subject, u.Email, u.Name, u.AvatarURL).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("find user: %w", err)
	}

	err = s.db.QueryRowContext(ctx, `
		INSERT INTO users (id, email, name, avatar_url, external_provider, external_subject, registered_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'google', $5, $6, $6, $6)
		ON CONFLICT (external_provider, external_subject) DO UPDATE
		SET email = excluded.email, name = excluded.name, avatar_url = excluded.avatar_url, updated_at = excluded.updated_at
		RETURNING id`,
		u.ID, u.Email, u.Name, u.AvatarURL, identity.Subject, u.RegisteredAt).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("save user: %w", err)
	}
	return id, nil
}

// User returns the user with the given id.
func (s *Store) User(ctx context.Context, id uuid.UUID) (User, error) {
	u := User{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT email, name, avatar_url, registered_at FROM users WHERE id = $1`, id).
		Scan(&u.Email, &u.Name, &u.AvatarURL, &u.RegisteredAt)
	if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	return u, nil
}

func newUser(identity Identity) (User, error) {
	if !identity.EmailVerified {
		return User{}, ErrEmailNotVerified
	}
	if strings.TrimSpace(identity.Subject) == "" {
		return User{}, ErrExternalIdentity
	}
	email, err := cleanEmail(identity.Email)
	if err != nil {
		return User{}, err
	}
	name := strings.TrimSpace(identity.Name)
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	return User{
		ID:           uuid.New(),
		Email:        email,
		Name:         name,
		AvatarURL:    cleanAvatar(identity.AvatarURL),
		RegisteredAt: time.Now(),
	}, nil
}

func cleanEmail(s string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(s))
	local, domain, _ := strings.Cut(email, "@")
	label, topLevel, _ := strings.Cut(domain, ".")
	if local == "" || label == "" || topLevel == "" || strings.Contains(domain, "@") || strings.ContainsAny(email, " \t\n") {
		return "", ErrEmail
	}
	return email, nil
}

// cleanAvatar returns "" for anything but a web address, because a bad picture
// must not stop the sign in.
func cleanAvatar(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return s
}
