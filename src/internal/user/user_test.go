package user

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func TestNewUser(t *testing.T) {
	valid := Identity{Subject: "sub", Email: "Ana@Example.com ", EmailVerified: true, Name: " Ana ", AvatarURL: "https://example.com/a.png"}
	tests := []struct {
		name    string
		change  func(*Identity)
		want    User
		wantErr error
	}{
		{
			name:   "cleans e-mail and name",
			change: func(*Identity) {},
			want:   User{Email: "ana@example.com", Name: "Ana", AvatarURL: "https://example.com/a.png"},
		},
		{
			name:   "blank name becomes the e-mail user",
			change: func(i *Identity) { i.Name = "  " },
			want:   User{Email: "ana@example.com", Name: "ana", AvatarURL: "https://example.com/a.png"},
		},
		{
			name:   "bad avatar is dropped",
			change: func(i *Identity) { i.AvatarURL = "javascript:alert(1)" },
			want:   User{Email: "ana@example.com", Name: "Ana"},
		},
		{name: "e-mail not verified", change: func(i *Identity) { i.EmailVerified = false }, wantErr: ErrEmailNotVerified},
		{name: "blank subject", change: func(i *Identity) { i.Subject = " " }, wantErr: ErrExternalIdentity},
		{name: "bad e-mail", change: func(i *Identity) { i.Email = "ana" }, wantErr: ErrEmail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identity := valid
			tt.change(&identity)

			got, err := newUser(identity)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("newUser(%+v) error = %v, want %v", identity, err, tt.wantErr)
			}
			if diff := cmp.Diff(tt.want, got, cmpopts.IgnoreFields(User{}, "ID", "RegisteredAt")); diff != "" {
				t.Errorf("newUser(%+v) mismatch (-want +got):\n%s", identity, diff)
			}
		})
	}
}

func TestCleanEmail(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{" Ana@Example.COM ", "ana@example.com"},
		{"a@b.c.d", "a@b.c.d"},
		{"", ""},
		{"ana", ""},
		{"@example.com", ""},
		{"ana@", ""},
		{"ana@example", ""},
		{"ana@.com", ""},
		{"ana@example.", ""},
		{"ana@b@example.com", ""},
		{"a na@example.com", ""},
	}
	for _, tt := range tests {
		got, err := cleanEmail(tt.in)
		if got != tt.want || (err != nil) != (tt.want == "") {
			t.Errorf("cleanEmail(%q) = %q, %v, want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestCleanAvatar(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{" https://example.com/a.png ", "https://example.com/a.png"},
		{"HTTP://example.com/a.png", "HTTP://example.com/a.png"},
		{"", ""},
		{"/a.png", ""},
		{"https:///a.png", ""},
		{"ftp://example.com/a.png", ""},
		{"https://exa mple.com", ""},
	}
	for _, tt := range tests {
		if got := cleanAvatar(tt.in); got != tt.want {
			t.Errorf("cleanAvatar(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSignIn(t *testing.T) {
	db := postgrestest.New(t)
	var identity Identity
	s := NewStore(db, func(context.Context, string) (Identity, error) { return identity, nil })

	var ids []uuid.UUID
	for _, identity = range []Identity{
		{Subject: "ana", Email: "ana@example.com", EmailVerified: true, Name: "Ana"},
		{Subject: "ana", Email: "ana@example.com", EmailVerified: true, Name: "Ana"},
		{Subject: "ana", Email: "ana@new.example.com", EmailVerified: true, Name: "Ana Lima", AvatarURL: "https://example.com/a.png"},
		{Subject: "bia", Email: "ana@new.example.com", EmailVerified: true, Name: "Bia"},
	} {
		id, err := s.SignIn(t.Context(), "token")
		if err != nil {
			t.Fatalf("SignIn(%+v) error = %v, want nil", identity, err)
		}
		ids = append(ids, id)
	}

	if ids[0] != ids[1] || ids[0] != ids[2] {
		t.Errorf("SignIn returned ids %v for one subject, want the same id", ids[:3])
	}
	if ids[3] == ids[0] {
		t.Errorf("SignIn returned id %v for another subject with the same e-mail, want a new id", ids[3])
	}
	got, err := s.User(t.Context(), ids[0])
	if err != nil {
		t.Fatalf("User(%v) error = %v, want nil", ids[0], err)
	}
	want := User{ID: ids[0], Email: "ana@new.example.com", Name: "Ana Lima", AvatarURL: "https://example.com/a.png"}
	if diff := cmp.Diff(want, got, cmpopts.IgnoreFields(User{}, "RegisteredAt")); diff != "" {
		t.Errorf("User(%v) mismatch (-want +got):\n%s", ids[0], diff)
	}
}

func TestSignInRefusesToken(t *testing.T) {
	s := NewStore(nil, func(context.Context, string) (Identity, error) { return Identity{}, ErrTokenExpired })

	if id, err := s.SignIn(t.Context(), "token"); !errors.Is(err, ErrTokenExpired) || id != uuid.Nil {
		t.Errorf("SignIn(expired token) = %v, %v, want no id and %v", id, err, ErrTokenExpired)
	}
}

// TestSignInConcurrently covers a page that sends many requests on the first
// access of a user.
func TestSignInConcurrently(t *testing.T) {
	s := NewStore(postgrestest.New(t), func(_ context.Context, token string) (Identity, error) {
		return Identity{Subject: token, Email: token + "@example.com", EmailVerified: true}, nil
	})

	for _, token := range []string{"ana", "bia", "caio"} {
		ids := make([]uuid.UUID, 12)
		var wg sync.WaitGroup
		for i := range ids {
			wg.Go(func() {
				var err error
				if ids[i], err = s.SignIn(t.Context(), token); err != nil {
					t.Errorf("SignIn(%q) error = %v, want nil", token, err)
				}
			})
		}
		wg.Wait()

		for _, id := range ids {
			if id != ids[0] {
				t.Errorf("SignIn(%q) returned ids %v, want the same id", token, ids)
				break
			}
		}
	}
}
