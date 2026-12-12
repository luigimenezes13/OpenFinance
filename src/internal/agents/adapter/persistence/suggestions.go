package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
)

const uniqueViolation = "23505"

// refusals are the unique indexes of the table and the domain error each one
// stands for.
var refusals = map[string]error{
	"agent_suggestions_origin": suggestion.ErrAlreadySuggested,
	"agent_suggestions_open":   suggestion.ErrAwaitingAnswer,
}

// Suggestions stores the suggestions of the agents.
type Suggestions struct {
	db *sql.DB
}

var _ suggestion.Repository = (*Suggestions)(nil)

func NewSuggestions(db *sql.DB) *Suggestions {
	return &Suggestions{db: db}
}

func (r *Suggestions) Add(ctx context.Context, s *suggestion.Suggestion) error {
	m := s.Memento()
	points, err := json.Marshal(checkedPointsOf(m.Rationale))
	if err != nil {
		return fmt.Errorf("encode checked points: %w", err)
	}
	_, err = postgres.Using(ctx, r.db).ExecContext(ctx, `
		INSERT INTO agent_suggestions (
			id, recipient_id, agent, nature, action, rationale, checked_points,
			origin_event_id, origin_event_name, origin_occurred_at, status, suggested_at, expires_at, answered_by, answered_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		m.ID.UUID(), m.Recipient.UUID(), m.Agent.String(), m.Nature.Code(), m.Action.Code(), m.Rationale.Text(), string(points),
		m.Origin.EventID(), m.Origin.EventName(), m.Origin.OccurredAt(), m.Status.Code(), m.SuggestedAt, m.ExpiresAt,
		answeredBy(m.Answer), nullTime(m.Answer.At()))
	return refusalOf(err)
}

func refusalOf(err error) error {
	violation, isDatabaseError := errors.AsType[*pgconn.PgError](err)
	if !isDatabaseError || violation.Code != uniqueViolation {
		return wrapped("insert suggestion", err)
	}
	refusal, known := refusals[violation.ConstraintName]
	if !known {
		return wrapped("insert suggestion", err)
	}
	return refusal
}

func wrapped(doing string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", doing, err)
}

const selectSuggestion = `
	SELECT id, recipient_id, agent, nature, action, rationale, checked_points,
		origin_event_id, origin_event_name, origin_occurred_at, status, suggested_at, expires_at, answered_by, answered_at
	FROM agent_suggestions `

func (r *Suggestions) ByID(ctx context.Context, id suggestion.ID) (*suggestion.Suggestion, error) {
	found, err := scanSuggestion(postgres.Using(ctx, r.db).QueryRowContext(ctx, selectSuggestion+`WHERE id = $1 FOR UPDATE`, id.UUID()).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, suggestion.ErrNotFound
	}
	return found, wrapped("select suggestion", err)
}

func (r *Suggestions) ByRecipient(ctx context.Context, recipient user.ID) (suggestion.Suggestions, error) {
	return r.list(ctx, selectSuggestion+`WHERE recipient_id = $1 ORDER BY suggested_at DESC, id`, recipient.UUID())
}

func (r *Suggestions) LapsedOn(ctx context.Context, now time.Time) (suggestion.Suggestions, error) {
	return r.list(ctx, selectSuggestion+`WHERE status = 'suggested' AND expires_at <= $1 ORDER BY expires_at, id FOR UPDATE SKIP LOCKED`, now)
}

func (r *Suggestions) list(ctx context.Context, query string, argument any) (suggestion.Suggestions, error) {
	rows, err := postgres.Using(ctx, r.db).QueryContext(ctx, query, argument)
	if err != nil {
		return suggestion.Suggestions{}, fmt.Errorf("select suggestions: %w", err)
	}
	found, err := collect(rows, scanSuggestion)
	if err != nil {
		return suggestion.Suggestions{}, fmt.Errorf("select suggestions: %w", err)
	}
	return suggestion.NewSuggestions(found...), nil
}

func (r *Suggestions) SaveAll(ctx context.Context, suggestions suggestion.Suggestions) error {
	var failed error
	suggestions.Each(func(s *suggestion.Suggestion) { failed = errors.Join(failed, r.save(ctx, s)) })
	return failed
}

func (r *Suggestions) save(ctx context.Context, s *suggestion.Suggestion) error {
	m := s.Memento()
	_, err := postgres.Using(ctx, r.db).ExecContext(ctx,
		`UPDATE agent_suggestions SET status = $2, answered_by = $3, answered_at = $4 WHERE id = $1`,
		m.ID.UUID(), m.Status.Code(), answeredBy(m.Answer), nullTime(m.Answer.At()))
	return wrapped("update suggestion", err)
}

func answeredBy(answer suggestion.Answer) uuid.NullUUID {
	return uuid.NullUUID{UUID: answer.By().UUID(), Valid: answer.IsGiven()}
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: !t.IsZero()}
}

func collect[T any](rows *sql.Rows, scan func(func(...any) error) (T, error)) ([]T, error) {
	defer rows.Close()
	var found []T
	for rows.Next() {
		item, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, item)
	}
	return found, rows.Err()
}
