package api

import (
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	agentsevents "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/eventmapper"
	agentspersistence "github.com/luigimenezes13/OpenFinance/src/internal/agents/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/acceptsuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/answering"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/declinesuggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/application/listsuggestions"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	recipient "github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

var (
	suggestedAt = time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	expiresAt   = suggestedAt.Add(7 * 24 * time.Hour)
	originAt    = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
)

type suggestionsClient struct {
	portfolioClient
	now *atomic.Pointer[time.Time]
}

func (c suggestionsClient) at(moment time.Time) { c.now.Store(&moment) }

func startSuggestions(t *testing.T) suggestionsClient {
	t.Helper()
	db := postgrestest.New(t)
	now := &atomic.Pointer[time.Time]{}
	start := suggestedAt.Add(time.Hour)
	now.Store(&start)
	clock := func() time.Time { return *now.Load() }
	unitOfWork := agentsUnitOfWork(db)
	stored := agentspersistence.NewSuggestions(db)
	answers := answering.Dependencies{Suggestions: stored, UnitOfWork: unitOfWork, Now: clock}
	s := NewServer(ledger.NewStore(db), user.NewStore(db, emailVerifier), mockbank.Bank{}, nil, db.PingContext, slog.New(slog.DiscardHandler)).
		WithSuggestions(&Suggestions{
			Lister:   listsuggestions.New(listsuggestions.Dependencies{Suggestions: stored, Now: clock}),
			Acceptor: acceptsuggestion.New(answers),
			Decliner: declinesuggestion.New(answers),
		})
	srv := httptest.NewServer(s.Handler(nil))
	t.Cleanup(srv.Close)
	return suggestionsClient{portfolioClient{t, srv.URL, db}, now}
}

func agentsUnitOfWork(db *sql.DB) *agentspersistence.UnitOfWork {
	mappers := must(outbox.NewMappers(agentsevents.All()...))
	subscriptions := must(outbox.NewSubscriptions(outbox.NewDomainEventLog(slog.New(slog.DiscardHandler), mappers.EventNames()...)))
	queue := must(outbox.NewQueue(db, subscriptions, outbox.DefaultConfig(slog.New(slog.DiscardHandler))))
	return agentspersistence.NewUnitOfWork(db, queue.Writer(mappers))
}

func (c suggestionsClient) userID(as string) uuid.UUID {
	c.t.Helper()
	_, body := c.send(as, "GET", "/v1/me", "")
	return uuid.MustParse(field(body, "user_id").(string))
}

func (c suggestionsClient) suggestTo(as string, eventID uuid.UUID) string {
	c.t.Helper()
	to := must(recipient.NewID(c.userID(as)))
	rationale := must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
		must(suggestion.NewCheckedPoint("Retorno da carteira", "0,42%"))))
	made := must(suggestion.Suggest(
		must(suggestion.NewID(uuid.New())),
		to,
		must(suggestion.NewAgentKey("benchmark-watcher")),
		suggestion.Organization,
		must(suggestion.NewOrigin(eventID, "PositionRecorded", originAt)),
		suggestion.ReviewPerformanceReport,
		rationale,
		suggestion.DefaultValidity(),
		suggestion.AdviceDisabled{},
		suggestedAt,
	))
	if err := agentspersistence.NewSuggestions(c.db).Add(c.t.Context(), made); err != nil {
		c.t.Fatalf("store suggestion: %v", err)
	}
	return made.ID().String()
}

func TestSuggestionsList(t *testing.T) {
	c := startSuggestions(t)
	eventID := uuid.New()
	id := c.suggestTo("ana", eventID)
	c.suggestTo("bruno", uuid.New())

	t.Run("should list the suggestions made to the user with their rationale and origin", func(t *testing.T) {
		status, body := c.send("ana", "GET", "/v1/suggestions", "")

		want := map[string]any{"suggestions": []any{map[string]any{
			"id":     id,
			"agent":  "benchmark-watcher",
			"nature": "organization",
			"action": "review_performance_report",
			"rationale": map[string]any{
				"text":           "Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
				"checked_points": []any{map[string]any{"label": "Retorno da carteira", "value": "0,42%"}},
			},
			"origin":       map[string]any{"event_id": eventID.String(), "event_name": "PositionRecorded", "occurred_at": "2026-12-01T00:00:00Z"},
			"status":       "suggested",
			"suggested_at": "2026-12-01T10:00:00Z",
			"expires_at":   "2026-12-08T10:00:00Z",
			"answered_at":  nil,
		}}}
		if status != http.StatusOK {
			t.Fatalf("GET /v1/suggestions = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(want, body); diff != "" {
			t.Errorf("body mismatch (-want +got):\n%s", diff)
		}
	})
	tests := []struct {
		name       string
		query      string
		now        time.Time
		wantStatus int
		wantCount  int
		wantCode   any
	}{
		{"should list nothing in a status no suggestion is in", "?status=accepted", suggestedAt, http.StatusOK, 0, nil},
		{"should list the open suggestion when asked for suggested ones", "?status=suggested", suggestedAt, http.StatusOK, 1, nil},
		{"should never list a lapsed suggestion as suggested", "?status=suggested", expiresAt, http.StatusOK, 0, nil},
		{"should list a lapsed suggestion as expired", "?status=expired", expiresAt, http.StatusOK, 1, nil},
		{"should refuse a status it does not know", "?status=pending", suggestedAt, http.StatusUnprocessableEntity, 0, "invalid_suggestion_status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.at(tt.now)

			status, body := c.send("ana", "GET", "/v1/suggestions"+tt.query, "")

			if status != tt.wantStatus {
				t.Fatalf("GET = %d %v, want %d", status, body, tt.wantStatus)
			}
			if tt.wantCode != nil {
				if errorCode(body) != tt.wantCode {
					t.Errorf("code = %v, want %v", errorCode(body), tt.wantCode)
				}
				return
			}
			if got := len(field(body, "suggestions").([]any)); got != tt.wantCount {
				t.Errorf("listed %d suggestions, want %d", got, tt.wantCount)
			}
		})
	}
}

func TestSuggestionsAnswer(t *testing.T) {
	inTime := suggestedAt.Add(time.Hour)
	tests := []struct {
		name       string
		as         string
		path       func(id string) string
		before     string
		now        time.Time
		wantStatus int
		wantCode   any
		wantState  string
	}{
		{"should accept the suggestion of the recipient", "ana", accepting, "", inTime, http.StatusOK, nil, "accepted"},
		{"should decline the suggestion of the recipient", "ana", refusing, "", inTime, http.StatusOK, nil, "declined"},
		{"should not find the suggestion of someone else", "bruno", accepting, "", inTime, http.StatusNotFound, "suggestion_not_found", ""},
		{"should refuse a second answer", "ana", refusing, "/acceptance", inTime, http.StatusConflict, "suggestion_already_answered", ""},
		{"should refuse an answer after the validity with its own code", "ana", accepting, "", expiresAt, http.StatusConflict, "suggestion_expired", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := startSuggestions(t)
			id := c.suggestTo("ana", uuid.New())
			c.at(tt.now)
			if tt.before != "" {
				if status, body := c.send("ana", "POST", "/v1/suggestions/"+id+tt.before, ""); status != http.StatusOK {
					t.Fatalf("first answer = %d %v", status, body)
				}
			}

			status, body := c.send(tt.as, "POST", tt.path(id), "")

			if status != tt.wantStatus {
				t.Fatalf("POST %s = %d %v, want %d", tt.path(id), status, body, tt.wantStatus)
			}
			if tt.wantCode != nil && errorCode(body) != tt.wantCode {
				t.Errorf("code = %v, want %v", errorCode(body), tt.wantCode)
			}
			if tt.wantState != "" && (field(body, "status") != tt.wantState || field(body, "answered_at") != "2026-12-01T11:00:00Z" || field(body, "id") != id) {
				t.Errorf("body = %v, want %s answered at 2026-12-01T11:00:00Z", body, tt.wantState)
			}
		})
	}
	t.Run("should store the expiry of a late answer", func(t *testing.T) {
		c := startSuggestions(t)
		id := c.suggestTo("ana", uuid.New())
		c.at(expiresAt)
		c.send("ana", "POST", accepting(id), "")

		var stored string
		if err := c.db.QueryRowContext(t.Context(), `SELECT status FROM agent_suggestions WHERE id = $1`, id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != "expired" {
			t.Errorf("stored status = %q, want expired", stored)
		}
	})
	t.Run("should not find an unknown suggestion", func(t *testing.T) {
		c := startSuggestions(t)

		status, body := c.send("ana", "POST", refusing(uuid.NewString()), "")

		if status != http.StatusNotFound || errorCode(body) != "suggestion_not_found" {
			t.Errorf("POST unknown = %d %v, want 404 suggestion_not_found", status, body)
		}
	})
	t.Run("should refuse an id that is not a uuid", func(t *testing.T) {
		c := startSuggestions(t)

		status, body := c.send("ana", "POST", accepting("42"), "")

		if status != http.StatusBadRequest || errorCode(body) != "bad_request" {
			t.Errorf("POST 42 = %d %v, want 400 bad_request", status, body)
		}
	})
}

func accepting(id string) string { return "/v1/suggestions/" + id + "/acceptance" }

func refusing(id string) string { return "/v1/suggestions/" + id + "/refusal" }
