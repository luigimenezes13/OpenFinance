// Package declinesuggestion is the use case of the recipient declining a
// suggestion.
package declinesuggestion

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/answering"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Decliner struct {
	responder *answering.Responder
}

func New(d answering.Dependencies) *Decliner {
	return &Decliner{responder: answering.NewResponder(d, decline)}
}

func (d *Decliner) Decline(ctx context.Context, id suggestion.ID, by user.ID) (view.Suggestion, error) {
	return d.responder.Respond(ctx, id, by)
}

func decline(s *suggestion.Suggestion, by user.ID, now time.Time) error {
	return s.Decline(by, now)
}
