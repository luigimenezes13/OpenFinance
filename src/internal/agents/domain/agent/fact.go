package agent

import (
	"maps"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// Fact is the event that woke an agent up, already translated from the
// envelope of its producer: what happened, when, to whom, and its data.
type Fact struct {
	origin     suggestion.Origin
	concerning user.ID
	data       Data
}

func NewFact(origin suggestion.Origin, concerning user.ID, data Data) (Fact, error) {
	if origin == (suggestion.Origin{}) {
		return Fact{}, suggestion.ErrOrigin
	}
	if concerning == (user.ID{}) {
		return Fact{}, suggestion.ErrIdentity
	}
	return Fact{origin: origin, concerning: concerning, data: data}, nil
}

func (f Fact) Origin() suggestion.Origin { return f.origin }

func (f Fact) EventName() string { return f.origin.EventName() }

func (f Fact) OccurredAt() time.Time { return f.origin.OccurredAt() }

// Concerning is the user the event is about, who receives what the agent
// suggests.
func (f Fact) Concerning() user.ID { return f.concerning }

func (f Fact) Data() Data { return f.data }

// Data are the fields of the payload of the event, as text.
type Data struct {
	values map[string]string
}

func NewData(values map[string]string) Data {
	return Data{values: maps.Clone(values)}
}

func (d Data) Value(key string) (string, bool) {
	value, found := d.values[key]
	return value, found
}
