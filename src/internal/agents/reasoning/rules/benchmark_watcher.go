// Package rules holds the agents that reason by fixed rules, with no model
// behind them. Each rule only reads and proposes; none of them names a
// holding, recommends a product or promises a return.
package rules

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

const watchedDays = 30

// BenchmarkWatcher proposes reviewing the performance report when the
// portfolio returned less than its benchmark over the 30 days ending on the
// day of the fact. It is a report of what happened, not advice.
type BenchmarkWatcher struct {
	reader performance.Reader
}

func NewBenchmarkWatcher(reader performance.Reader) BenchmarkWatcher {
	return BenchmarkWatcher{reader: reader}
}

// Consider proposes nothing, and fails nothing, when the window cannot be
// measured whole: no position in it, a portfolio tracked only after it began,
// or a benchmark that published nothing in it. Any other failure to read is
// returned, so the fact is considered again later.
func (w BenchmarkWatcher) Consider(ctx context.Context, fact agent.Fact) (agent.Proposal, bool, error) {
	window := performance.WindowEndingOn(performance.DayOf(fact.OccurredAt()), watchedDays)
	comparison, err := w.reader.Compare(ctx, fact.Concerning(), window)
	if errors.Is(err, performance.ErrNotMeasurable) {
		return agent.Proposal{}, false, nil
	}
	if err != nil {
		return agent.Proposal{}, false, err
	}
	if !comparison.Covers(window) || !comparison.PortfolioTrailsBenchmark() {
		return agent.Proposal{}, false, nil
	}
	return w.proposalFor(window, comparison)
}

func (w BenchmarkWatcher) proposalFor(window performance.Window, comparison performance.Comparison) (agent.Proposal, bool, error) {
	portfolio := percent(comparison.PortfolioReturn())
	benchmark := percent(comparison.BenchmarkReturn())
	name := comparison.BenchmarkName()
	text := fmt.Sprintf("Nos últimos %d dias a sua carteira rendeu %s e o %s rendeu %s. O relatório de desempenho mostra o período em detalhe.", watchedDays, portfolio, name, benchmark)
	rationale, err := rationaleOf(text,
		[2]string{"Janela", fmt.Sprintf("%s a %s", date(window.From()), date(window.To()))},
		[2]string{"Retorno da carteira", portfolio},
		[2]string{"Retorno do " + name, benchmark},
		[2]string{name + " publicado até", date(comparison.BenchmarkPublishedUntil())},
	)
	if err != nil {
		return agent.Proposal{}, false, err
	}
	return agent.Propose(suggestion.ReviewPerformanceReport, rationale), true, nil
}

func rationaleOf(text string, labelled ...[2]string) (suggestion.Rationale, error) {
	points := make([]suggestion.CheckedPoint, 0, len(labelled))
	for _, pair := range labelled {
		point, err := suggestion.NewCheckedPoint(pair[0], pair[1])
		if err != nil {
			return suggestion.Rationale{}, err
		}
		points = append(points, point)
	}
	return suggestion.NewRationale(text, points...)
}

var hundred = big.NewRat(100, 1)

// percent writes the return as a Brazilian percentage with two places,
// rounding halves away from zero, computed exactly.
func percent(r performance.Return) string {
	scaled := new(big.Rat).Mul(r.Ratio(), hundred)
	return strings.Replace(scaled.FloatString(2), ".", ",", 1) + "%"
}

func date(day performance.Day) string {
	return day.Time().Format("02/01/2006")
}
