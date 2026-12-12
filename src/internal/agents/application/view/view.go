// Package view holds what the use cases of the agents context hand to the
// outside: plain data, never the aggregate.
package view

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

type CheckedPoint struct {
	Label string
	Value string
}

type Origin struct {
	EventID    string
	EventName  string
	OccurredAt time.Time
}

// Suggestion is a suggestion as its recipient sees it at a moment. Status is
// the status at that moment, so a lapsed suggestion reads expired even before
// the periodic expiry stored it. AnsweredAt is the zero time while unanswered.
type Suggestion struct {
	ID            string
	Agent         string
	Nature        string
	Action        string
	Rationale     string
	CheckedPoints []CheckedPoint
	Origin        Origin
	Status        string
	SuggestedAt   time.Time
	ExpiresAt     time.Time
	AnsweredAt    time.Time
}

func Of(s *suggestion.Suggestion, now time.Time) Suggestion {
	m := s.Memento()
	return Suggestion{
		ID:            m.ID.String(),
		Agent:         m.Agent.String(),
		Nature:        m.Nature.Code(),
		Action:        m.Action.Code(),
		Rationale:     m.Rationale.Text(),
		CheckedPoints: pointsOf(m.Rationale),
		Origin:        originOf(m.Origin),
		Status:        s.StatusOn(now).Code(),
		SuggestedAt:   m.SuggestedAt,
		ExpiresAt:     m.ExpiresAt,
		AnsweredAt:    m.Answer.At(),
	}
}

func OfAll(suggestions suggestion.Suggestions, now time.Time) []Suggestion {
	views := make([]Suggestion, 0, suggestions.Count())
	suggestions.Each(func(s *suggestion.Suggestion) {
		views = append(views, Of(s, now))
	})
	return views
}

func pointsOf(rationale suggestion.Rationale) []CheckedPoint {
	points := []CheckedPoint{}
	rationale.Points().Each(func(p suggestion.CheckedPoint) {
		points = append(points, CheckedPoint{Label: p.Label(), Value: p.Value()})
	})
	return points
}

func originOf(origin suggestion.Origin) Origin {
	return Origin{EventID: origin.EventID().String(), EventName: origin.EventName(), OccurredAt: origin.OccurredAt()}
}
