package agent_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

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
	origin    = must(suggestion.NewOrigin(uuid.MustParse("00000000-0000-0000-0000-0000000000e1"), "PositionRecorded", now.Add(-time.Hour)))
	fact      = must(agent.NewFact(origin, ana, agent.NewData(map[string]string{"holding_id": "h-1"})))
	rationale = must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."))
	proposal  = agent.Propose(suggestion.ReviewPerformanceReport, rationale)
)

// reasoning proposes what it was given, or nothing, and remembers the facts.
type reasoning struct {
	proposal   agent.Proposal
	proposes   bool
	considered []agent.Fact
}

func (r *reasoning) Consider(_ context.Context, fact agent.Fact) (agent.Proposal, bool, error) {
	r.considered = append(r.considered, fact)
	return r.proposal, r.proposes, nil
}

func newAgent(key string, nature suggestion.Nature, reactsTo ...string) agent.Agent {
	return agent.New(must(suggestion.NewAgentKey(key)), nature, &reasoning{proposal: proposal, proposes: true}, reactsTo...)
}

func TestFact(t *testing.T) {
	t.Run("should carry the origin, the user it concerns and the data of the event", func(t *testing.T) {
		value, found := fact.Data().Value("holding_id")
		if fact.Origin() != origin || fact.Concerning() != ana || fact.EventName() != "PositionRecorded" || !fact.OccurredAt().Equal(origin.OccurredAt()) || !found || value != "h-1" {
			t.Errorf("fact = %+v, want the position of ana", fact)
		}
	})
	t.Run("should keep its data from changes to the map it was built from", func(t *testing.T) {
		values := map[string]string{"holding_id": "h-1"}
		data := agent.NewData(values)
		values["holding_id"] = "h-2"

		if got, _ := data.Value("holding_id"); got != "h-1" {
			t.Errorf("Value() = %q, want h-1", got)
		}
	})
	tests := []struct {
		name       string
		origin     suggestion.Origin
		concerning user.ID
		want       error
	}{
		{"should refuse a fact without an origin", suggestion.Origin{}, ana, suggestion.ErrOrigin},
		{"should refuse a fact that concerns nobody", origin, user.ID{}, suggestion.ErrIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := agent.NewFact(tt.origin, tt.concerning, agent.NewData(nil)); !errors.Is(err, tt.want) {
				t.Errorf("NewFact() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAgent(t *testing.T) {
	t.Run("should react only to the events it names", func(t *testing.T) {
		watcher := newAgent("benchmark-watcher", suggestion.Organization, "PositionRecorded")
		if !watcher.ReactsTo("PositionRecorded") || watcher.ReactsTo("MovementRegistered") {
			t.Error("benchmark-watcher reacts to the wrong events")
		}
	})
	t.Run("should ask its reasoning about the fact", func(t *testing.T) {
		thinking := &reasoning{proposal: proposal, proposes: true}
		watcher := agent.New(must(suggestion.NewAgentKey("benchmark-watcher")), suggestion.Organization, thinking, "PositionRecorded")

		got, proposed, err := watcher.Consider(t.Context(), fact)

		if err != nil || !proposed || !cmp.Equal(got, proposal, proposalTypes) || len(thinking.considered) != 1 {
			t.Errorf("Consider() = %v, %v, %v, want the proposal of its reasoning", got, proposed, err)
		}
	})
	t.Run("should suggest from the fact and the proposal, valid for a week by default", func(t *testing.T) {
		watcher := newAgent("benchmark-watcher", suggestion.Organization, "PositionRecorded")
		id := must(suggestion.NewID(uuid.MustParse("00000000-0000-0000-0000-000000000051")))

		s := must(watcher.Suggest(id, fact, proposal, suggestion.AdviceDisabled{}, now))

		m := s.Memento()
		if m.ID != id || m.Recipient != ana || m.Agent.String() != "benchmark-watcher" || m.Nature != suggestion.Organization ||
			m.Origin != origin || m.Action != suggestion.ReviewPerformanceReport || !m.ExpiresAt.Equal(now.Add(7*24*time.Hour)) {
			t.Errorf("Suggest() = %+v, want the suggestion of the watcher to ana", m)
		}
	})
	t.Run("should suggest with the validity of its registration", func(t *testing.T) {
		watcher := newAgent("benchmark-watcher", suggestion.Organization, "PositionRecorded").ValidFor(must(suggestion.NewValidity(48 * time.Hour)))
		id := must(suggestion.NewID(uuid.New()))

		s := must(watcher.Suggest(id, fact, proposal, suggestion.AdviceDisabled{}, now))

		if got := s.Memento().ExpiresAt; !got.Equal(now.Add(48 * time.Hour)) {
			t.Errorf("ExpiresAt = %v, want two days later", got)
		}
	})
	t.Run("should be refused by the domain when it suggests investment advice", func(t *testing.T) {
		reviewer := newAgent("allocation-reviewer", suggestion.InvestmentAdvice, "PositionRecorded")

		if _, err := reviewer.Suggest(must(suggestion.NewID(uuid.New())), fact, proposal, suggestion.AdviceDisabled{}, now); !errors.Is(err, suggestion.ErrAdviceDisabled) {
			t.Errorf("Suggest() error = %v, want %v", err, suggestion.ErrAdviceDisabled)
		}
	})
	t.Run("should suggest investment advice when the policy allows advice to the operator", func(t *testing.T) {
		reviewer := newAgent("allocation-reviewer", suggestion.InvestmentAdvice, "PositionRecorded")

		s, err := reviewer.Suggest(must(suggestion.NewID(uuid.New())), fact, proposal, suggestion.AdviceToOperator{}, now)

		if err != nil || s.Memento().Nature != suggestion.InvestmentAdvice {
			t.Errorf("Suggest() = %v, %v, want an investment advice suggestion", s, err)
		}
	})
}

func TestRoster(t *testing.T) {
	watcher := newAgent("benchmark-watcher", suggestion.Organization, "PositionRecorded")
	reviewer := newAgent("allocation-reviewer", suggestion.InvestmentAdvice, "PositionRecorded", "InvestorProfileAssessed")
	keeper := newAgent("connection-keeper", suggestion.Organization, "ConnectionLapsed")

	tests := []struct {
		name    string
		allowed agent.Natures
		want    []string
		events  []string
	}{
		{"should register only organization agents while advice is off", agent.AllowNatures(suggestion.Organization),
			[]string{"benchmark-watcher", "connection-keeper"}, []string{"ConnectionLapsed", "PositionRecorded"}},
		{"should register advice agents too when advice is on", agent.AllowNatures(suggestion.Organization, suggestion.InvestmentAdvice),
			[]string{"benchmark-watcher", "allocation-reviewer", "connection-keeper"}, []string{"ConnectionLapsed", "InvestorProfileAssessed", "PositionRecorded"}},
		{"should register no agent when no nature is allowed", agent.AllowNatures(), nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			roster := agent.NewRoster(tt.allowed, watcher, reviewer, keeper)

			if diff := cmp.Diff(tt.want, keys(roster)); diff != "" {
				t.Errorf("roster mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.events, roster.EventNames()); diff != "" {
				t.Errorf("EventNames() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should name the agents that react to an event", func(t *testing.T) {
		roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization, suggestion.InvestmentAdvice), watcher, reviewer, keeper)

		if diff := cmp.Diff([]string{"benchmark-watcher", "allocation-reviewer"}, keys(roster.ReactingTo("PositionRecorded"))); diff != "" {
			t.Errorf("ReactingTo() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should stop at the first agent that fails", func(t *testing.T) {
		roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization), watcher, keeper)
		failure := errors.New("failed")
		visited := 0

		err := roster.Each(func(agent.Agent) error { visited++; return failure })

		if !errors.Is(err, failure) || visited != 1 {
			t.Errorf("Each() = %v after %d agents, want the failure after one", err, visited)
		}
	})
}

func keys(roster agent.Roster) []string {
	var got []string
	roster.Each(func(a agent.Agent) error {
		got = append(got, a.Key().String())
		return nil
	})
	return got
}

var proposalTypes = cmp.AllowUnexported(agent.Proposal{}, suggestion.Action{}, suggestion.Rationale{}, suggestion.CheckedPoints{})
