package rules

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// Catalog is every agent that reasons by rules. The roster decides which of
// them run, by the natures the configuration allows.
func Catalog(reader performance.Reader) ([]agent.Agent, error) {
	watcher, err := suggestion.NewAgentKey("benchmark-watcher")
	if err != nil {
		return nil, err
	}
	return []agent.Agent{
		agent.New(watcher, suggestion.Organization, NewBenchmarkWatcher(reader), "PositionRecorded"),
	}, nil
}
