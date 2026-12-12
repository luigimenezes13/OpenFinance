package answering_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/acceptsuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/answering"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/applicationtest"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/declinesuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type respond func(ctx context.Context, d answering.Dependencies, id suggestion.ID, by user.ID) (view.Suggestion, error)

func accepting(ctx context.Context, d answering.Dependencies, id suggestion.ID, by user.ID) (view.Suggestion, error) {
	return acceptsuggestion.New(d).Accept(ctx, id, by)
}

func declining(ctx context.Context, d answering.Dependencies, id suggestion.ID, by user.ID) (view.Suggestion, error) {
	return declinesuggestion.New(d).Decline(ctx, id, by)
}

type fixture struct {
	dependencies answering.Dependencies
	suggestions  *memory.Suggestions
	unitOfWork   *memory.UnitOfWork
	stored       *suggestion.Suggestion
}

func newFixture(t *testing.T, now time.Time) fixture {
	t.Helper()
	f := fixture{suggestions: &memory.Suggestions{}, unitOfWork: &memory.UnitOfWork{}}
	f.stored = applicationtest.SuggestionTo(applicationtest.Ana, suggestion.ReviewPerformanceReport)
	if err := f.suggestions.Add(t.Context(), f.stored); err != nil {
		t.Fatal(err)
	}
	f.dependencies = answering.Dependencies{Suggestions: f.suggestions, UnitOfWork: f.unitOfWork, Now: func() time.Time { return now }}
	return f
}

func (f fixture) statusOf(t *testing.T) string {
	t.Helper()
	found, err := f.suggestions.ByID(t.Context(), f.stored.ID())
	if err != nil {
		t.Fatal(err)
	}
	return found.Memento().Status.Code()
}

func TestRespond(t *testing.T) {
	inTime := applicationtest.SuggestedAt.Add(time.Hour)
	late := applicationtest.ExpiresAt.Add(time.Minute)
	tests := []struct {
		name       string
		respond    respond
		now        time.Time
		by         user.ID
		wantErr    error
		wantStatus string
		wantEvents []string
	}{
		{"should accept and publish the acceptance", accepting, inTime, applicationtest.Ana, nil, "accepted", []string{"SuggestionAccepted"}},
		{"should decline and publish the refusal", declining, inTime, applicationtest.Ana, nil, "declined", []string{"SuggestionDeclined"}},
		{"should refuse an acceptance by someone else and change nothing", accepting, inTime, applicationtest.Bruno, suggestion.ErrNotRecipient, "suggested", nil},
		{"should refuse a refusal by someone else and change nothing", declining, inTime, applicationtest.Bruno, suggestion.ErrNotRecipient, "suggested", nil},
		{"should refuse a late acceptance and store the expiry", accepting, late, applicationtest.Ana, suggestion.ErrExpired, "expired", []string{"SuggestionExpired"}},
		{"should refuse a late refusal and store the expiry", declining, late, applicationtest.Ana, suggestion.ErrExpired, "expired", []string{"SuggestionExpired"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.now)

			got, err := tt.respond(t.Context(), f.dependencies, f.stored.ID(), tt.by)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if status := f.statusOf(t); status != tt.wantStatus {
				t.Errorf("stored status = %q, want %q", status, tt.wantStatus)
			}
			if diff := cmp.Diff(tt.wantEvents, f.unitOfWork.Names(), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("published events mismatch (-want +got):\n%s", diff)
			}
			if tt.wantErr == nil && (got.Status != tt.wantStatus || !got.AnsweredAt.Equal(tt.now)) {
				t.Errorf("view = %+v, want status %q answered at %v", got, tt.wantStatus, tt.now)
			}
		})
	}
	t.Run("should refuse a second answer", func(t *testing.T) {
		f := newFixture(t, inTime)
		if _, err := accepting(t.Context(), f.dependencies, f.stored.ID(), applicationtest.Ana); err != nil {
			t.Fatal(err)
		}

		_, err := declining(t.Context(), f.dependencies, f.stored.ID(), applicationtest.Ana)

		if !errors.Is(err, suggestion.ErrAlreadyAnswered) || f.statusOf(t) != "accepted" {
			t.Errorf("second answer = %v with status %q, want %v and still accepted", err, f.statusOf(t), suggestion.ErrAlreadyAnswered)
		}
	})
	t.Run("should not find an unknown suggestion", func(t *testing.T) {
		f := newFixture(t, inTime)
		unknown, err := suggestion.NewID(uuid.New())
		if err != nil {
			t.Fatal(err)
		}

		_, err = accepting(t.Context(), f.dependencies, unknown, applicationtest.Ana)

		if !errors.Is(err, suggestion.ErrNotFound) {
			t.Errorf("Accept(unknown) = %v, want %v", err, suggestion.ErrNotFound)
		}
	})
}
