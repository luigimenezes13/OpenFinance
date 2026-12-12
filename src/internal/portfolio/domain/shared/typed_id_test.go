package shared_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func TestNewTypedID(t *testing.T) {
	value := uuid.MustParse("6f1c2a52-58a4-4a65-b0a7-6c2d1b9f0d11")
	tests := []struct {
		name    string
		value   uuid.UUID
		wantErr error
	}{
		{"should keep a ready uuid", value, nil},
		{"should refuse the nil uuid", uuid.Nil, shared.ErrIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shared.NewTypedID[shared.Investor](tt.value)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewTypedID(%v) error = %v, want %v", tt.value, err, tt.wantErr)
			}
			if err == nil && got.UUID() != tt.value {
				t.Errorf("NewTypedID(%v).UUID() = %v, want %v", tt.value, got.UUID(), tt.value)
			}
		})
	}
}

func TestTypedIDEquality(t *testing.T) {
	value := uuid.MustParse("6f1c2a52-58a4-4a65-b0a7-6c2d1b9f0d11")
	t.Run("should be equal for the same uuid", func(t *testing.T) {
		left, _ := shared.NewInvestorID(value)
		right, _ := shared.NewInvestorID(value)
		if left != right {
			t.Errorf("NewInvestorID(%v) twice differ: %v and %v", value, left, right)
		}
	})
	t.Run("should print the uuid", func(t *testing.T) {
		id, _ := shared.NewInvestorID(value)
		if id.String() != value.String() {
			t.Errorf("String() = %q, want %q", id.String(), value.String())
		}
	})
}
