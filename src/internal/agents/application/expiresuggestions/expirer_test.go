package expiresuggestions_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/applicationtest"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/expiresuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

func TestExpirer(t *testing.T) {
	tests := []struct {
		name       string
		now        time.Time
		wantStatus string
		wantEvents []string
	}{
		{"should leave a suggestion still within its validity", applicationtest.ExpiresAt.Add(-time.Second), "suggested", nil},
		{"should expire a suggestion once its validity has passed", applicationtest.ExpiresAt, "expired", []string{"SuggestionExpired"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suggestions := &memory.Suggestions{}
			unitOfWork := &memory.UnitOfWork{}
			stored := applicationtest.SuggestionTo(applicationtest.Ana, suggestion.ReviewPerformanceReport)
			if err := suggestions.Add(t.Context(), stored); err != nil {
				t.Fatal(err)
			}
			expirer := expiresuggestions.New(expiresuggestions.Dependencies{Suggestions: suggestions, UnitOfWork: unitOfWork, Now: func() time.Time { return tt.now }})

			if err := expirer.Expire(t.Context()); err != nil {
				t.Fatalf("Expire() error = %v", err)
			}

			found, err := suggestions.ByID(t.Context(), stored.ID())
			if err != nil {
				t.Fatal(err)
			}
			if status := found.Memento().Status.Code(); status != tt.wantStatus {
				t.Errorf("stored status = %q, want %q", status, tt.wantStatus)
			}
			if diff := cmp.Diff(tt.wantEvents, unitOfWork.Names(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("published events mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should leave an answered suggestion alone", func(t *testing.T) {
		suggestions := &memory.Suggestions{}
		unitOfWork := &memory.UnitOfWork{}
		stored := applicationtest.SuggestionTo(applicationtest.Ana, suggestion.ReviewPerformanceReport)
		if err := stored.Accept(applicationtest.Ana, applicationtest.SuggestedAt); err != nil {
			t.Fatal(err)
		}
		if err := suggestions.Add(t.Context(), stored); err != nil {
			t.Fatal(err)
		}
		expirer := expiresuggestions.New(expiresuggestions.Dependencies{Suggestions: suggestions, UnitOfWork: unitOfWork, Now: func() time.Time { return applicationtest.ExpiresAt.Add(time.Hour) }})

		if err := expirer.Expire(t.Context()); err != nil || len(unitOfWork.Names()) != 0 {
			t.Errorf("Expire() = %v publishing %v, want nil and nothing", err, unitOfWork.Names())
		}
	})
}
