package rules_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/reasoning/rules"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

var (
	ana      = must(user.NewID(uuid.MustParse("00000000-0000-0000-0000-0000000000a1")))
	recorded = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	window   = performance.WindowEndingOn(performance.DayOf(recorded), 30)
)

type reader struct {
	comparison performance.Comparison
	err        error
	asked      []performance.Window
}

func (r *reader) Compare(_ context.Context, investor user.ID, w performance.Window) (performance.Comparison, error) {
	r.asked = append(r.asked, w)
	return r.comparison, r.err
}

func comparison(measuredFrom performance.Day, portfolio, cdi string, publishedUntil performance.Day) performance.Comparison {
	measured := must(performance.NewWindow(measuredFrom, window.To()))
	return performance.NewComparison(measured, must(performance.ParseReturn(portfolio)), "CDI", must(performance.ParseReturn(cdi)), publishedUntil)
}

func positionRecorded() agent.Fact {
	origin := must(suggestion.NewOrigin(uuid.New(), "PositionRecorded", recorded))
	return must(agent.NewFact(origin, ana, agent.NewData(map[string]string{"holding_id": uuid.NewString()})))
}

type shown struct {
	Action string
	Text   string
	Points [][2]string
}

func show(p agent.Proposal) shown {
	got := shown{Action: p.Action().Code(), Text: p.Rationale().Text()}
	p.Rationale().Points().Each(func(point suggestion.CheckedPoint) {
		got.Points = append(got.Points, [2]string{point.Label(), point.Value()})
	})
	return got
}

func TestBenchmarkWatcher(t *testing.T) {
	published := window.To().AddDays(-1)
	tests := []struct {
		name       string
		comparison performance.Comparison
		err        error
		want       *shown
		wantErr    error
	}{
		{
			name:       "should propose to review the performance report when the portfolio trails the CDI",
			comparison: comparison(window.From(), "0.00420000", "0.01010000", published),
			want: &shown{
				Action: "review_performance_report",
				Text:   "Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%. O relatório de desempenho mostra o período em detalhe.",
				Points: [][2]string{
					{"Janela", "01/11/2026 a 01/12/2026"},
					{"Retorno da carteira", "0,42%"},
					{"Retorno do CDI", "1,01%"},
					{"CDI publicado até", "30/11/2026"},
				},
			},
		},
		{
			name:       "should round the percentages to two places and show a loss with its sign",
			comparison: comparison(window.From(), "-0.00125000", "0.00999999", published),
			want: &shown{
				Action: "review_performance_report",
				Text:   "Nos últimos 30 dias a sua carteira rendeu -0,13% e o CDI rendeu 1,00%. O relatório de desempenho mostra o período em detalhe.",
				Points: [][2]string{
					{"Janela", "01/11/2026 a 01/12/2026"},
					{"Retorno da carteira", "-0,13%"},
					{"Retorno do CDI", "1,00%"},
					{"CDI publicado até", "30/11/2026"},
				},
			},
		},
		{name: "should propose nothing when the portfolio matches the CDI", comparison: comparison(window.From(), "0.01010000", "0.01010000", published)},
		{name: "should propose nothing when the portfolio beats the CDI", comparison: comparison(window.From(), "0.02000000", "0.01010000", published)},
		{name: "should propose nothing when the portfolio was tracked only after the window began", comparison: comparison(window.From().AddDays(1), "0.00100000", "0.01010000", published)},
		{name: "should propose nothing when the CDI published no rate in the window", comparison: comparison(window.From(), "0.00100000", "0", performance.Day{})},
		{name: "should propose nothing and fail nothing when the window cannot be measured", err: performance.ErrNotMeasurable},
		{name: "should fail when the comparison cannot be read now", err: errBenchmarkDown, wantErr: errBenchmarkDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			read := &reader{comparison: tt.comparison, err: tt.err}
			watcher := rules.NewBenchmarkWatcher(read)

			proposal, proposed, err := watcher.Consider(t.Context(), positionRecorded())

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Consider() error = %v, want %v", err, tt.wantErr)
			}
			if proposed != (tt.want != nil) {
				t.Fatalf("Consider() proposed = %v, want %v", proposed, tt.want != nil)
			}
			if diff := cmp.Diff([]performance.Window{window}, read.asked, cmp.AllowUnexported(performance.Window{}, performance.Day{})); diff != "" {
				t.Errorf("asked windows mismatch (-want +got):\n%s", diff)
			}
			if tt.want != nil {
				if diff := cmp.Diff(*tt.want, show(proposal)); diff != "" {
					t.Errorf("proposal mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

var errBenchmarkDown = errors.New("benchmark down")

func TestCatalog(t *testing.T) {
	tests := []struct {
		name    string
		allowed agent.Natures
		agents  []string
		events  []string
	}{
		{"should register only the benchmark watcher while advice is off", agent.AllowNatures(suggestion.Organization),
			[]string{"benchmark-watcher"}, []string{"PositionRecorded"}},
		{"should register the allocation reviewer as advice reacting to positions and profiles once advice is on", agent.AllowNatures(suggestion.Organization, suggestion.InvestmentAdvice),
			[]string{"benchmark-watcher", "allocation-reviewer"}, []string{"InvestorProfileAssessed", "PositionRecorded"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog, err := rules.Catalog(&reader{}, &driftReader{})
			if err != nil {
				t.Fatal(err)
			}

			roster := agent.NewRoster(tt.allowed, catalog...)

			if diff := cmp.Diff(tt.events, roster.EventNames()); diff != "" {
				t.Errorf("event names mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.agents, keysOf(roster)); diff != "" {
				t.Errorf("agents mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should never ask the drift while advice is off", func(t *testing.T) {
		drifts := &driftReader{allocation: drifted}
		catalog, err := rules.Catalog(&reader{err: performance.ErrNotMeasurable}, drifts)
		if err != nil {
			t.Fatal(err)
		}

		err = agent.NewRoster(agent.AllowNatures(suggestion.Organization), catalog...).ReactingTo("PositionRecorded").Each(func(a agent.Agent) error {
			_, _, err := a.Consider(t.Context(), positionRecorded())
			return err
		})

		if err != nil || len(drifts.asked) != 0 {
			t.Errorf("Consider() error = %v and the drift was asked %d times, want nil and never", err, len(drifts.asked))
		}
	})
}

func keysOf(roster agent.Roster) []string {
	keys := []string{}
	_ = roster.Each(func(a agent.Agent) error {
		keys = append(keys, a.Key().String())
		return nil
	})
	return keys
}
