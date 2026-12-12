package suggestaction_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/memory"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/suggestaction"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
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
	now       = time.Date(2026, time.December, 11, 10, 0, 0, 0, time.UTC)
	ana       = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	rationale = must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."))
	proposal  = agent.Propose(suggestion.ReviewPerformanceReport, rationale)
)

type silent struct{}

func (silent) Consider(context.Context, agent.Fact) (agent.Proposal, bool, error) {
	return agent.Proposal{}, false, nil
}

func newAgent(key string, nature suggestion.Nature) agent.Agent {
	return agent.New(must(suggestion.NewAgentKey(key)), nature, silent{}, "PositionRecorded")
}

func factFrom(eventID uuid.UUID) agent.Fact {
	origin := must(suggestion.NewOrigin(eventID, "PositionRecorded", now.Add(-time.Hour)))
	return must(agent.NewFact(origin, ana, agent.NewData(nil)))
}

type fixture struct {
	suggester   *suggestaction.Suggester
	suggestions *memory.Suggestions
	unitOfWork  *memory.UnitOfWork
}

func newFixture() fixture {
	f := fixture{suggestions: &memory.Suggestions{}, unitOfWork: &memory.UnitOfWork{}}
	f.suggester = suggestaction.New(suggestaction.Dependencies{
		Suggestions: f.suggestions,
		UnitOfWork:  f.unitOfWork,
		Policy:      suggestion.AdviceDisabled{},
		Now:         func() time.Time { return now },
		NewID:       uuid.New,
	})
	return f
}

func TestSuggester(t *testing.T) {
	watcher := newAgent("benchmark-watcher", suggestion.Organization)

	t.Run("should store the suggestion and publish that an action was suggested", func(t *testing.T) {
		f := newFixture()

		if err := f.suggester.Suggest(t.Context(), watcher, factFrom(uuid.New()), proposal); err != nil {
			t.Fatalf("Suggest() error = %v", err)
		}

		if f.suggestions.Count() != 1 {
			t.Errorf("stored %d suggestions, want 1", f.suggestions.Count())
		}
		if diff := cmp.Diff([]string{"ActionSuggested"}, f.unitOfWork.Names()); diff != "" {
			t.Errorf("published events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should create nothing and fail nothing when the same event arrives again", func(t *testing.T) {
		f := newFixture()
		fact := factFrom(uuid.New())
		must(struct{}{}, f.suggester.Suggest(t.Context(), watcher, fact, proposal))

		err := f.suggester.Suggest(t.Context(), watcher, fact, proposal)

		if err != nil || f.suggestions.Count() != 1 || len(f.unitOfWork.Names()) != 1 {
			t.Errorf("Suggest() again = %v with %d suggestions, want nil and still one", err, f.suggestions.Count())
		}
	})
	t.Run("should create nothing and fail nothing while the same action awaits an answer", func(t *testing.T) {
		f := newFixture()
		must(struct{}{}, f.suggester.Suggest(t.Context(), watcher, factFrom(uuid.New()), proposal))

		err := f.suggester.Suggest(t.Context(), watcher, factFrom(uuid.New()), proposal)

		if err != nil || f.suggestions.Count() != 1 {
			t.Errorf("Suggest() of another event = %v with %d suggestions, want nil and still one", err, f.suggestions.Count())
		}
	})
	t.Run("should refuse investment advice and store nothing", func(t *testing.T) {
		f := newFixture()
		reviewer := newAgent("allocation-reviewer", suggestion.InvestmentAdvice)

		err := f.suggester.Suggest(t.Context(), reviewer, factFrom(uuid.New()), proposal)

		if !errors.Is(err, suggestion.ErrAdviceDisabled) || f.suggestions.Count() != 0 || len(f.unitOfWork.Names()) != 0 {
			t.Errorf("Suggest(advice) = %v with %d suggestions, want %v and none", err, f.suggestions.Count(), suggestion.ErrAdviceDisabled)
		}
	})
}
