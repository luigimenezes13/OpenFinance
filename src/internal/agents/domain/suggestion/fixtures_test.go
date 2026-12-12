package suggestion_test

import (
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/events"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	suggestedAt = time.Date(2026, time.December, 11, 10, 0, 0, 0, time.UTC)
	expiresAt   = suggestedAt.Add(7 * 24 * time.Hour)
	ana         = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	bia         = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000b1")))
	suggestion1 = must(suggestion.NewID(uuid.MustParse("00000000-0000-0000-0000-000000000051")))
	watcher     = must(suggestion.NewAgentKey("benchmark-watcher"))
	origin      = must(suggestion.NewOrigin(uuid.MustParse("00000000-0000-0000-0000-0000000000e1"), "PositionRecorded", suggestedAt.Add(-time.Hour)))
	rationale   = must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
		must(suggestion.NewCheckedPoint("Janela", "2026-11-11 a 2026-12-11")),
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%")),
	))
	week = must(suggestion.NewValidity(7 * 24 * time.Hour))
)

// adviceEnabled stands for a policy that does not exist, to prove the
// aggregate asks the policy rather than refusing advice on its own.
type adviceEnabled struct{}

func (adviceEnabled) AllowsAdvice() bool { return true }

func suggest(nature suggestion.Nature, policy suggestion.AdvicePolicy) (*suggestion.Suggestion, error) {
	return suggestion.Suggest(suggestion1, ana, watcher, nature, origin, suggestion.ReviewPerformanceReport, rationale, week, policy, suggestedAt)
}

func suggested() *suggestion.Suggestion {
	s := must(suggest(suggestion.Organization, suggestion.AdviceDisabled{}))
	s.RecordedEvents()
	return s
}

func eventNames(recorded []events.Event) []string {
	names := []string{}
	for _, event := range recorded {
		names = append(names, event.Name())
	}
	return names
}
