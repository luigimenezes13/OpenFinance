package listsuggestions_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/applicationtest"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/listsuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

func statuses(views []view.Suggestion) []string {
	found := []string{}
	for _, v := range views {
		found = append(found, v.Status)
	}
	return found
}

func TestLister(t *testing.T) {
	suggestions := &memory.Suggestions{}
	answered := applicationtest.SuggestionTo(applicationtest.Ana, suggestion.ReviewAllocation)
	if err := answered.Decline(applicationtest.Ana, applicationtest.SuggestedAt); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*suggestion.Suggestion{
		applicationtest.SuggestionTo(applicationtest.Ana, suggestion.ReviewPerformanceReport),
		answered,
		applicationtest.SuggestionTo(applicationtest.Bruno, suggestion.ReviewPerformanceReport),
	} {
		if err := suggestions.Add(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	inTime := applicationtest.SuggestedAt.Add(time.Hour)
	tests := []struct {
		name   string
		now    time.Time
		status string
		want   []string
	}{
		{"should list every suggestion to the recipient when no status is asked", inTime, "", []string{"suggested", "declined"}},
		{"should list only the suggestions in the asked status", inTime, "declined", []string{"declined"}},
		{"should list a lapsed suggestion as expired", applicationtest.ExpiresAt, "", []string{"expired", "declined"}},
		{"should never list a lapsed suggestion as suggested", applicationtest.ExpiresAt, "suggested", []string{}},
		{"should list a lapsed suggestion when expired ones are asked", applicationtest.ExpiresAt, "expired", []string{"expired"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lister := listsuggestions.New(listsuggestions.Dependencies{Suggestions: suggestions, Now: func() time.Time { return tt.now }})

			got, err := lister.List(t.Context(), applicationtest.Ana, tt.status)

			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, statuses(got), cmpopts.SortSlices(func(a, b string) bool { return a < b })); diff != "" {
				t.Errorf("statuses mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should refuse an unknown status", func(t *testing.T) {
		lister := listsuggestions.New(listsuggestions.Dependencies{Suggestions: suggestions, Now: func() time.Time { return inTime }})

		_, err := lister.List(t.Context(), applicationtest.Ana, "pending")

		if !errors.Is(err, suggestion.ErrStatus) {
			t.Errorf("List(pending) = %v, want %v", err, suggestion.ErrStatus)
		}
	})
	t.Run("should show the rationale, the checked points and the origin", func(t *testing.T) {
		lister := listsuggestions.New(listsuggestions.Dependencies{Suggestions: suggestions, Now: func() time.Time { return inTime }})

		got, err := lister.List(t.Context(), applicationtest.Ana, "suggested")

		if err != nil || len(got) != 1 {
			t.Fatalf("List() = %v, %v", got, err)
		}
		want := []view.CheckedPoint{{Label: "Janela", Value: "01/11/2026 a 01/12/2026"}}
		if diff := cmp.Diff(want, got[0].CheckedPoints); diff != "" || got[0].Origin.EventName != "PositionRecorded" || got[0].Agent != "benchmark-watcher" {
			t.Errorf("view = %+v, points diff %s", got[0], diff)
		}
	})
}
