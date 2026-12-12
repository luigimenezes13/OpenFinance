package subscriber_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/subscriber"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	investor  = uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	holding   = uuid.MustParse("00000000-0000-0000-0000-0000000000c3")
	asOf      = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	rationale = must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."))
)

type reasoning struct {
	proposes bool
	err      error
	seen     []agent.Fact
}

func (r *reasoning) Consider(_ context.Context, fact agent.Fact) (agent.Proposal, bool, error) {
	r.seen = append(r.seen, fact)
	return agent.Propose(suggestion.ReviewPerformanceReport, rationale), r.proposes, r.err
}

type suggested struct {
	agent    string
	eventID  uuid.UUID
	investor uuid.UUID
}

type suggester struct {
	err  error
	made []suggested
}

func (s *suggester) Suggest(_ context.Context, author agent.Agent, fact agent.Fact, _ agent.Proposal) error {
	s.made = append(s.made, suggested{agent: author.Key().String(), eventID: fact.Origin().EventID(), investor: fact.Concerning().UUID()})
	return s.err
}

func agentOf(key string, r *reasoning, reactsTo ...string) agent.Agent {
	return agent.New(must(suggestion.NewAgentKey(key)), suggestion.Organization, r, reactsTo...)
}

func envelope(name string, version int, payload any) outbox.Envelope {
	return outbox.Envelope{ID: uuid.New(), Name: name, Version: version, OccurredAt: asOf, Payload: must(json.Marshal(payload))}
}

func positionRecorded() outbox.Envelope {
	return envelope("PositionRecorded", 1, map[string]string{"holding_id": holding.String(), "investor_id": investor.String(), "as_of": "2026-12-01"})
}

func investorProfileAssessed(version int) outbox.Envelope {
	return envelope("InvestorProfileAssessed", version, map[string]string{"investor_id": investor.String(), "risk_profile": "moderate", "valid_until": "2028-12-01"})
}

func TestSubscriber(t *testing.T) {
	t.Run("should subscribe as agents to every event some agent reacts to", func(t *testing.T) {
		roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization),
			agentOf("benchmark-watcher", &reasoning{}, "PositionRecorded"),
			agentOf("movement-watcher", &reasoning{}, "MovementRegistered", "PositionRecorded"),
		)

		got := subscriber.New(roster, &suggester{})

		if got.Name != "agents" {
			t.Errorf("Name = %q, want agents", got.Name)
		}
		if diff := cmp.Diff([]string{"MovementRegistered", "PositionRecorded"}, got.Events); diff != "" {
			t.Errorf("Events mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should suggest what each reacting agent proposes about the fact of the investor", func(t *testing.T) {
		watching := &reasoning{proposes: true}
		quiet := &reasoning{}
		other := &reasoning{proposes: true}
		roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization),
			agentOf("benchmark-watcher", watching, "PositionRecorded"),
			agentOf("quiet-watcher", quiet, "PositionRecorded"),
			agentOf("movement-watcher", other, "MovementRegistered"),
		)
		made := &suggester{}
		delivered := positionRecorded()

		if err := subscriber.New(roster, made).Receive(t.Context(), delivered); err != nil {
			t.Fatalf("Receive() error = %v", err)
		}

		want := []suggested{{agent: "benchmark-watcher", eventID: delivered.ID, investor: investor}}
		if diff := cmp.Diff(want, made.made, cmp.AllowUnexported(suggested{})); diff != "" {
			t.Errorf("suggestions mismatch (-want +got):\n%s", diff)
		}
		if len(quiet.seen) != 1 || len(other.seen) != 0 {
			t.Errorf("considered by quiet %d and other %d times, want 1 and 0", len(quiet.seen), len(other.seen))
		}
		fact := watching.seen[0]
		value, _ := fact.Data().Value("holding_id")
		if fact.EventName() != "PositionRecorded" || !fact.OccurredAt().Equal(asOf) || value != holding.String() {
			t.Errorf("fact = %+v", fact)
		}
	})
	t.Run("should translate an assessed investor profile into a fact about the investor", func(t *testing.T) {
		reviewing := &reasoning{proposes: true}
		roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization), agentOf("allocation-reviewer", reviewing, "InvestorProfileAssessed"))
		made := &suggester{}
		delivered := investorProfileAssessed(1)

		if err := subscriber.New(roster, made).Receive(t.Context(), delivered); err != nil {
			t.Fatalf("Receive() error = %v", err)
		}

		want := []suggested{{agent: "allocation-reviewer", eventID: delivered.ID, investor: investor}}
		if diff := cmp.Diff(want, made.made, cmp.AllowUnexported(suggested{})); diff != "" {
			t.Errorf("suggestions mismatch (-want +got):\n%s", diff)
		}
		riskProfile, _ := reviewing.seen[0].Data().Value("risk_profile")
		if reviewing.seen[0].EventName() != "InvestorProfileAssessed" || riskProfile != "moderate" {
			t.Errorf("fact = %+v", reviewing.seen[0])
		}
	})
	errBroken := errors.New("broken")
	tests := []struct {
		name      string
		envelope  outbox.Envelope
		reasoning *reasoning
		suggester *suggester
		want      error
	}{
		{"should refuse a payload version it does not know", envelope("PositionRecorded", 2, map[string]string{"investor_id": investor.String()}), &reasoning{}, &suggester{}, subscriber.ErrUnknownPayload},
		{"should refuse a version of the assessed profile it does not know", investorProfileAssessed(2), &reasoning{}, &suggester{}, subscriber.ErrUnknownPayload},
		{"should refuse an event it does not know", envelope("HoldingClosed", 1, map[string]string{"investor_id": investor.String()}), &reasoning{}, &suggester{}, subscriber.ErrUnknownPayload},
		{"should refuse a payload without the investor", envelope("PositionRecorded", 1, map[string]string{"holding_id": holding.String()}), &reasoning{}, &suggester{}, subscriber.ErrPayload},
		{"should refuse a payload that is not flat text", envelope("PositionRecorded", 1, map[string]int{"investor_id": 1}), &reasoning{}, &suggester{}, subscriber.ErrPayload},
		{"should fail when an agent cannot reason now, so the event comes again", positionRecorded(), &reasoning{err: errBroken}, &suggester{}, errBroken},
		{"should fail when the suggestion cannot be stored now, so the event comes again", positionRecorded(), &reasoning{proposes: true}, &suggester{err: errBroken}, errBroken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			roster := agent.NewRoster(agent.AllowNatures(suggestion.Organization), agentOf("benchmark-watcher", tt.reasoning, "PositionRecorded", "HoldingClosed"))

			err := subscriber.New(roster, tt.suggester).Receive(t.Context(), tt.envelope)

			if !errors.Is(err, tt.want) {
				t.Errorf("Receive() error = %v, want %v", err, tt.want)
			}
		})
	}
}
