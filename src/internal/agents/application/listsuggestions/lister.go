// Package listsuggestions is the use case of a user reading the suggestions
// made to them, newest first.
package listsuggestions

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Dependencies struct {
	Suggestions suggestion.Repository
	Now         func() time.Time
}

type Lister struct {
	dependencies Dependencies
}

func New(d Dependencies) *Lister {
	return &Lister{dependencies: d}
}

// List reads the recipient's suggestions in the status the code names, or in
// any status when the code is empty. The status is the one at this moment, so
// a lapsed suggestion is listed as expired, never as suggested.
func (l *Lister) List(ctx context.Context, recipient user.ID, statusCode string) ([]view.Suggestion, error) {
	filter, err := suggestion.StatusFilterOf(statusCode)
	if err != nil {
		return nil, err
	}
	found, err := l.dependencies.Suggestions.ByRecipient(ctx, recipient)
	if err != nil {
		return nil, err
	}
	now := l.dependencies.Now()
	return view.OfAll(found.InStatusOn(filter, now), now), nil
}
