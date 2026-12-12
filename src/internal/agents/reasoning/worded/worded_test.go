package worded_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/reasoning/worded"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

const ruleText = "Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%."

var (
	ana      = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	recorded = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	fact     = must(agent.NewFact(must(suggestion.NewOrigin(uuid.New(), "PositionRecorded", recorded)), ana, agent.NewData(map[string]string{"holding_id": "h-1"})))
	watcher  = must(suggestion.NewAgentKey("benchmark-watcher"))
	reviewer = must(suggestion.NewAgentKey("allocation-reviewer"))
	proposal = agent.Propose(suggestion.ReviewPerformanceReport, must(suggestion.NewRationale(ruleText,
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%")),
		must(suggestion.NewCheckedPoint("Retorno do CDI", "1,01%")),
	)))
)

type rule struct {
	proposes bool
	err      error
}

func (r rule) Consider(context.Context, agent.Fact) (agent.Proposal, bool, error) {
	return proposal, r.proposes, r.err
}

type asked struct {
	Author string
	Action string
	Points [][2]string
}

type wording struct {
	text  string
	err   error
	asked []asked
}

func (w *wording) Word(_ context.Context, author suggestion.AgentKey, action suggestion.Action, points suggestion.CheckedPoints) (string, error) {
	var labelled [][2]string
	points.Each(func(point suggestion.CheckedPoint) {
		labelled = append(labelled, [2]string{point.Label(), point.Value()})
	})
	w.asked = append(w.asked, asked{Author: author.String(), Action: action.Code(), Points: labelled})
	return w.text, w.err
}

type shown struct {
	Action string
	Text   string
	Points [][2]string
}

func show(p agent.Proposal) shown {
	got := shown{Action: p.Action().Code(), Text: p.Rationale().Text()}
	p.CheckedPoints().Each(func(point suggestion.CheckedPoint) {
		got.Points = append(got.Points, [2]string{point.Label(), point.Value()})
	})
	return got
}

func decorate(key suggestion.AgentKey, nature suggestion.Nature, inner agent.Reasoning, words agent.Wording, log *slog.Logger) agent.Agent {
	return agent.New(key, nature, inner, "PositionRecorded").DecoratedBy(worded.Decorator(words, log))
}

var discard = slog.New(slog.DiscardHandler)

func TestDecorator(t *testing.T) {
	t.Run("should ask no wording when the rule proposes nothing", func(t *testing.T) {
		words := &wording{text: "A carteira rendeu 0,42%."}

		_, proposed, err := decorate(watcher, suggestion.Organization, rule{}, words, discard).Consider(t.Context(), fact)

		if err != nil || proposed || len(words.asked) != 0 {
			t.Errorf("Consider() = %v, %v after %d wordings, want nothing and no wording", proposed, err, len(words.asked))
		}
	})
	t.Run("should return the failure of the rule and ask no wording", func(t *testing.T) {
		failure := errors.New("rule failed")
		words := &wording{text: "A carteira rendeu 0,42%."}

		_, _, err := decorate(watcher, suggestion.Organization, rule{err: failure}, words, discard).Consider(t.Context(), fact)

		if !errors.Is(err, failure) || len(words.asked) != 0 {
			t.Errorf("Consider() error = %v after %d wordings, want the failure and no wording", err, len(words.asked))
		}
	})
	t.Run("should never ask the wording of an investment advice and keep its proposal untouched", func(t *testing.T) {
		words := &wording{text: "A carteira rendeu 0,42%."}

		got, proposed, err := decorate(reviewer, suggestion.InvestmentAdvice, rule{proposes: true}, words, discard).Consider(t.Context(), fact)

		if err != nil || !proposed || len(words.asked) != 0 {
			t.Fatalf("Consider() = %v, %v after %d wordings, want the proposal and no wording", proposed, err, len(words.asked))
		}
		if diff := cmp.Diff(show(proposal), show(got)); diff != "" {
			t.Errorf("proposal mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should replace the text of an organization proposal by the wording and keep its action and checked points", func(t *testing.T) {
		words := &wording{text: "  A carteira rendeu 0,42% e o CDI rendeu 1,01% no período.  "}

		got, proposed, err := decorate(watcher, suggestion.Organization, rule{proposes: true}, words, discard).Consider(t.Context(), fact)

		if err != nil || !proposed {
			t.Fatalf("Consider() = %v, %v, want a proposal", proposed, err)
		}
		want := show(proposal)
		want.Text = "A carteira rendeu 0,42% e o CDI rendeu 1,01% no período."
		if diff := cmp.Diff(want, show(got)); diff != "" {
			t.Errorf("proposal mismatch (-want +got):\n%s", diff)
		}
		wantAsked := []asked{{Author: "benchmark-watcher", Action: "review_performance_report", Points: show(proposal).Points}}
		if diff := cmp.Diff(wantAsked, words.asked); diff != "" {
			t.Errorf("wording asked mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestDecoratorKeepsTheTextOfTheRule(t *testing.T) {
	tests := []struct {
		name   string
		words  *wording
		reason string
	}{
		{"should keep the text of the rule when the wording fails", &wording{err: errors.New("openrouter: status 500")}, "openrouter: status 500"},
		{"should keep the text of the rule when the guard refuses the wording", &wording{text: "Venda a posição e compre um CDB."}, suggestion.ErrWordingRecommends.Error()},
		{"should keep the text of the rule when the wording invents a number", &wording{text: "A carteira rendeu 0,50%."}, suggestion.ErrWordingNumbers.Error()},
		{"should keep the text of the rule when the budget of calls is exhausted", &wording{err: errors.New("openrouter: call budget exhausted")}, "call budget exhausted"},
		{"should keep the text of the rule when the wording runs out of time", &wording{err: context.DeadlineExceeded}, context.DeadlineExceeded.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logged bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logged, nil))

			got, proposed, err := decorate(watcher, suggestion.Organization, rule{proposes: true}, tt.words, log).Consider(t.Context(), fact)

			if err != nil || !proposed {
				t.Fatalf("Consider() = %v, %v, want the proposal of the rule and no error", proposed, err)
			}
			if diff := cmp.Diff(show(proposal), show(got)); diff != "" {
				t.Errorf("proposal mismatch (-want +got):\n%s", diff)
			}
			line := logged.String()
			if !strings.Contains(line, "level=WARN") || !strings.Contains(line, "benchmark-watcher") || !strings.Contains(line, tt.reason) {
				t.Errorf("log = %q, want a warning naming the agent and %q", line, tt.reason)
			}
			if tt.words.text != "" && strings.Contains(line, tt.words.text) {
				t.Errorf("log = %q, want it without the refused text", line)
			}
		})
	}
}
