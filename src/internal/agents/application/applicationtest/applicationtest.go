// Package applicationtest builds the suggestions the use case tests start from.
package applicationtest

import (
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

var (
	SuggestedAt = time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	ExpiresAt   = SuggestedAt.Add(7 * 24 * time.Hour)
	Ana         = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	Bruno       = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000b2")))
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// SuggestionTo builds a suggestion of the benchmark watcher to the recipient,
// made at SuggestedAt and valid until ExpiresAt, with its event already pulled.
func SuggestionTo(recipient user.ID, action suggestion.Action) *suggestion.Suggestion {
	rationale := must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
		must(suggestion.NewCheckedPoint("Janela", "01/11/2026 a 01/12/2026"))))
	origin := must(suggestion.NewOrigin(uuid.New(), "PositionRecorded", SuggestedAt.Add(-time.Hour)))
	made := must(suggestion.Suggest(
		must(suggestion.NewID(uuid.New())),
		recipient,
		must(suggestion.NewAgentKey("benchmark-watcher")),
		suggestion.Organization,
		origin,
		action,
		rationale,
		suggestion.DefaultValidity(),
		suggestion.AdviceDisabled{},
		SuggestedAt,
	))
	made.RecordedEvents()
	return made
}
