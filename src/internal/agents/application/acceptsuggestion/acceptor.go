// Package acceptsuggestion is the use case of the recipient accepting a
// suggestion. Accepting records the answer and executes nothing.
package acceptsuggestion

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/answering"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type Acceptor struct {
	responder *answering.Responder
}

func New(d answering.Dependencies) *Acceptor {
	return &Acceptor{responder: answering.NewResponder(d, accept)}
}

func (a *Acceptor) Accept(ctx context.Context, id suggestion.ID, by user.ID) (view.Suggestion, error) {
	return a.responder.Respond(ctx, id, by)
}

func accept(s *suggestion.Suggestion, by user.ID, now time.Time) error {
	return s.Accept(by, now)
}
