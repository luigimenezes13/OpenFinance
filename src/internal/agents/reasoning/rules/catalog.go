package rules

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// reviewedDistance is how many percentage points an asset class may be from
// the reference share of the profile before the allocation reviewer speaks.
const reviewedDistance = 10

// Catalog is every agent that reasons by rules. The roster decides which of
// them run, by the natures the configuration allows.
func Catalog(performances performance.Reader, drifts drift.Reader) ([]agent.Agent, error) {
	watcher, err := suggestion.NewAgentKey("benchmark-watcher")
	if err != nil {
		return nil, err
	}
	reviewer, err := suggestion.NewAgentKey("allocation-reviewer")
	if err != nil {
		return nil, err
	}
	return []agent.Agent{
		agent.New(watcher, suggestion.Organization, NewBenchmarkWatcher(performances), "PositionRecorded"),
		agent.New(reviewer, suggestion.InvestmentAdvice, NewAllocationReviewer(drifts, drift.PercentagePoints(reviewedDistance)), "PositionRecorded", "InvestorProfileAssessed"),
	}, nil
}
