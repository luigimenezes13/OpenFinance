package outbox

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrDuplicateSubscriber  = errors.New("outbox: subscriber name already taken")
	ErrIncompleteSubscriber = errors.New("outbox: subscriber needs a name and a receiver")
	ErrUnknownSubscriber    = errors.New("outbox: delivery addressed to an unknown subscriber")
)

// Receiver takes one envelope to a subscriber.
type Receiver func(ctx context.Context, envelope Envelope) error

// Subscriber reacts to the envelopes of the events it names.
//
// Delivery is at least once. After a failed attempt, a timeout, a shutdown or
// a crash the same envelope, with the same ID, arrives again, so Receive must
// be safe to run more than once: when its effect is not harmless to repeat,
// it deduplicates on Envelope.ID. An error makes River retry this subscriber
// alone, with a growing backoff, and discard the delivery once the attempts
// run out; the other subscribers of the event are not affected. Name is stored
// with every pending delivery and is part of its uniqueness: renaming a
// subscriber makes a new one and orphans what was queued under the old name.
type Subscriber struct {
	Name    string
	Events  []string
	Receive Receiver
}

// Subscriptions knows the subscribers by name and by the events they want.
type Subscriptions struct {
	byName      map[string]Receiver
	byEventName map[string][]string
}

func NewSubscriptions(subscribers ...Subscriber) (*Subscriptions, error) {
	subscriptions := &Subscriptions{byName: map[string]Receiver{}, byEventName: map[string][]string{}}
	for _, subscriber := range subscribers {
		if err := subscriptions.Subscribe(subscriber); err != nil {
			return nil, err
		}
	}
	return subscriptions, nil
}

// Subscribe adds a subscriber to subscriptions a queue was already built
// with, for a subscriber that needs the writer of that queue to do its work.
// Subscribe before the queue starts: the subscriptions are only read while it
// runs.
func (s *Subscriptions) Subscribe(subscriber Subscriber) error {
	if subscriber.Name == "" || subscriber.Receive == nil {
		return fmt.Errorf("%w: %q", ErrIncompleteSubscriber, subscriber.Name)
	}
	if _, taken := s.byName[subscriber.Name]; taken {
		return fmt.Errorf("%w: %s", ErrDuplicateSubscriber, subscriber.Name)
	}
	s.byName[subscriber.Name] = subscriber.Receive
	for _, eventName := range subscriber.Events {
		s.byEventName[eventName] = append(s.byEventName[eventName], subscriber.Name)
	}
	return nil
}

func (s *Subscriptions) subscribersOf(eventName string) []string {
	return s.byEventName[eventName]
}

func (s *Subscriptions) receiverOf(subscriber string) (Receiver, error) {
	receive, known := s.byName[subscriber]
	if !known {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSubscriber, subscriber)
	}
	return receive, nil
}
