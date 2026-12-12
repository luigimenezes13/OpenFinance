package agent

import (
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// Natures are the natures of agent that the configuration allows.
type Natures struct {
	allowed []suggestion.Nature
}

func AllowNatures(natures ...suggestion.Nature) Natures {
	return Natures{allowed: slices.Clone(natures)}
}

func (n Natures) includes(nature suggestion.Nature) bool { return slices.Contains(n.allowed, nature) }

// Roster is the agents at work, in the order they were registered.
type Roster struct {
	agents []Agent
}

// NewRoster keeps only the candidates of an allowed nature. With investment
// advice off, an advice agent is not registered: it subscribes to no event
// and is never asked anything.
func NewRoster(allowed Natures, candidates ...Agent) Roster {
	refused := func(a Agent) bool { return !a.isOf(allowed) }
	return Roster{agents: slices.DeleteFunc(slices.Clone(candidates), refused)}
}

func (r Roster) ReactingTo(eventName string) Roster {
	indifferent := func(a Agent) bool { return !a.ReactsTo(eventName) }
	return Roster{agents: slices.DeleteFunc(slices.Clone(r.agents), indifferent)}
}

// EventNames are the events some agent of the roster reacts to, sorted and
// each once.
func (r Roster) EventNames() []string {
	var names []string
	for _, a := range r.agents {
		names = append(names, a.reactsTo...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Each visits the agents in order and stops at the first error.
func (r Roster) Each(visit func(Agent) error) error {
	for _, a := range r.agents {
		if err := visit(a); err != nil {
			return err
		}
	}
	return nil
}
