package ledger

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
)

func TestAddRuleConcurrently(t *testing.T) {
	s := NewStore(postgrestest.New(t))
	userID := uuid.New()
	c, err := s.CreateCategory(t.Context(), userID, "Comida", uuid.NullUUID{})
	if err != nil {
		t.Fatalf("CreateCategory() error = %v, want nil", err)
	}

	var added atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := s.AddRule(t.Context(), userID, c.ID, "IFOOD")
			if err == nil {
				added.Add(1)
				return
			}
			if !errors.Is(err, ErrDuplicateRule) {
				t.Errorf("AddRule(IFOOD) error = %v, want nil or %v", err, ErrDuplicateRule)
			}
		})
	}
	wg.Wait()

	if n := added.Load(); n != 1 {
		t.Errorf("AddRule(IFOOD) worked %d times, want once", n)
	}
}
