package persistence

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

type checkedPoint struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func checkedPointsOf(rationale suggestion.Rationale) []checkedPoint {
	points := []checkedPoint{}
	rationale.Points().Each(func(p suggestion.CheckedPoint) {
		points = append(points, checkedPoint{Label: p.Label(), Value: p.Value()})
	})
	return points
}

// suggestionRow is a row as the database has it, before it becomes the
// values of the domain.
type suggestionRow struct {
	id, recipient, originEventID                 uuid.UUID
	agent, nature, action, rationale, originName string
	status                                       string
	points                                       []byte
	originOccurredAt, suggestedAt, expiresAt     time.Time
	answeredBy                                   uuid.NullUUID
	answeredAt                                   sql.NullTime
}

func scanSuggestion(scan func(...any) error) (*suggestion.Suggestion, error) {
	var row suggestionRow
	err := scan(&row.id, &row.recipient, &row.agent, &row.nature, &row.action, &row.rationale, &row.points,
		&row.originEventID, &row.originName, &row.originOccurredAt, &row.status, &row.suggestedAt, &row.expiresAt,
		&row.answeredBy, &row.answeredAt)
	if err != nil {
		return nil, err
	}
	m, err := row.memento()
	if err != nil {
		return nil, err
	}
	return suggestion.FromMemento(m)
}

func (row suggestionRow) memento() (suggestion.Memento, error) {
	var reader valueReader
	m := suggestion.Memento{
		ID:          readValue(&reader, suggestion.NewID, row.id),
		Recipient:   readValue(&reader, user.NewID, row.recipient),
		Agent:       readValue(&reader, suggestion.NewAgentKey, row.agent),
		Nature:      readValue(&reader, suggestion.NatureOf, row.nature),
		Origin:      reader.origin(row.originEventID, row.originName, row.originOccurredAt),
		Action:      readValue(&reader, suggestion.ActionOf, row.action),
		Rationale:   reader.rationale(row.rationale, row.points),
		Status:      readValue(&reader, suggestion.StatusOf, row.status),
		SuggestedAt: row.suggestedAt.UTC(),
		ExpiresAt:   row.expiresAt.UTC(),
		Answer:      reader.answer(row.answeredBy, row.answeredAt),
	}
	return m, reader.failed
}

// valueReader reads the values of a row and joins their errors, so a row is
// read in one pass and fails once.
type valueReader struct {
	failed error
}

func readValue[T, From any](reader *valueReader, read func(From) (T, error), from From) T {
	value, err := read(from)
	reader.failed = errors.Join(reader.failed, err)
	return value
}

func (reader *valueReader) origin(eventID uuid.UUID, name string, occurredAt time.Time) suggestion.Origin {
	origin, err := suggestion.NewOrigin(eventID, name, occurredAt.UTC())
	reader.failed = errors.Join(reader.failed, err)
	return origin
}

func (reader *valueReader) rationale(text string, encoded []byte) suggestion.Rationale {
	var stored []checkedPoint
	reader.failed = errors.Join(reader.failed, json.Unmarshal(encoded, &stored))
	points := make([]suggestion.CheckedPoint, 0, len(stored))
	for _, point := range stored {
		points = append(points, readValue(reader, func(p checkedPoint) (suggestion.CheckedPoint, error) {
			return suggestion.NewCheckedPoint(p.Label, p.Value)
		}, point))
	}
	rationale, err := suggestion.NewRationale(text, points...)
	reader.failed = errors.Join(reader.failed, err)
	return rationale
}

func (reader *valueReader) answer(by uuid.NullUUID, at sql.NullTime) suggestion.Answer {
	if !by.Valid {
		return suggestion.Answer{}
	}
	return suggestion.NewAnswer(readValue(reader, user.NewID, by.UUID), at.Time.UTC())
}
