package user_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

func TestNewID(t *testing.T) {
	t.Run("should keep the uuid of the user", func(t *testing.T) {
		value := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
		got, err := user.NewID(value)
		if err != nil || got.UUID() != value || got.String() != value.String() {
			t.Errorf("NewID() = %v, %v, want %v", got, err, value)
		}
	})
	t.Run("should refuse the nil uuid", func(t *testing.T) {
		if _, err := user.NewID(uuid.Nil); !errors.Is(err, user.ErrIdentity) {
			t.Errorf("NewID(nil) error = %v, want %v", err, user.ErrIdentity)
		}
	})
}
