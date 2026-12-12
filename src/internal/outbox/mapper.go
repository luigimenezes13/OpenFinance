package outbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
)

var (
	ErrUnmappedEvent       = errors.New("outbox: event has no mapper")
	ErrDuplicateMapper     = errors.New("outbox: event already has a mapper")
	ErrUnexpectedEventType = errors.New("outbox: mapper received another event")
)

// Mapper turns one event into the payload of its envelope, in one version.
type Mapper interface {
	EventName() string
	Version() int
	Payload(event Event) (json.RawMessage, error)
}

type typedMapper[E Event, P any] struct {
	eventName string
	version   int
	toPayload func(event E) P
}

// MapperFor maps the event named eventName, of type E, to the payload P,
// encoded as JSON.
func MapperFor[E Event, P any](eventName string, version int, toPayload func(event E) P) Mapper {
	return typedMapper[E, P]{eventName: eventName, version: version, toPayload: toPayload}
}

func (m typedMapper[E, P]) EventName() string { return m.eventName }

func (m typedMapper[E, P]) Version() int { return m.version }

func (m typedMapper[E, P]) Payload(event Event) (json.RawMessage, error) {
	typed, matches := event.(E)
	if !matches {
		return nil, fmt.Errorf("%w: %s got %T", ErrUnexpectedEventType, m.eventName, event)
	}
	payload, err := json.Marshal(m.toPayload(typed))
	if err != nil {
		return nil, fmt.Errorf("outbox: encode the payload of %s: %w", m.eventName, err)
	}
	return payload, nil
}

// Mappers has one mapper for each event name.
type Mappers struct {
	byEventName map[string]Mapper
}

func NewMappers(mappers ...Mapper) (Mappers, error) {
	byEventName := make(map[string]Mapper, len(mappers))
	for _, mapper := range mappers {
		if _, taken := byEventName[mapper.EventName()]; taken {
			return Mappers{}, fmt.Errorf("%w: %s", ErrDuplicateMapper, mapper.EventName())
		}
		byEventName[mapper.EventName()] = mapper
	}
	return Mappers{byEventName: byEventName}, nil
}

// Seal puts event in an envelope with an id of its own. An event without a
// mapper is an error, so a new event cannot be recorded and silently dropped.
func (m Mappers) Seal(event Event) (Envelope, error) {
	mapper, mapped := m.byEventName[event.Name()]
	if !mapped {
		return Envelope{}, fmt.Errorf("%w: %s", ErrUnmappedEvent, event.Name())
	}
	payload, err := mapper.Payload(event)
	if err != nil {
		return Envelope{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Envelope{}, fmt.Errorf("outbox: envelope id: %w", err)
	}
	return Envelope{ID: id, Name: event.Name(), Version: mapper.Version(), OccurredAt: event.OccurredAt(), Payload: payload}, nil
}

func (m Mappers) sealAll(recorded []Event) ([]Envelope, error) {
	envelopes := make([]Envelope, 0, len(recorded))
	for _, event := range recorded {
		envelope, err := m.Seal(event)
		if err != nil {
			return nil, err
		}
		envelopes = append(envelopes, envelope)
	}
	return envelopes, nil
}

func (m Mappers) EventNames() []string {
	return slices.Sorted(maps.Keys(m.byEventName))
}
