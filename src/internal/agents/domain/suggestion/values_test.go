package suggestion_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

func TestNewAgentKey(t *testing.T) {
	for _, key := range []string{"benchmark-watcher", "allocation-reviewer", "categorizer"} {
		t.Run("should accept the key "+key, func(t *testing.T) {
			if got, err := suggestion.NewAgentKey(key); err != nil || got.String() != key {
				t.Errorf("NewAgentKey(%q) = %v, %v, want the key", key, got, err)
			}
		})
	}
	for _, key := range []string{"", "Benchmark Watcher", "-watcher", "watcher-", "watcher_2", " watcher"} {
		t.Run("should refuse the key "+key, func(t *testing.T) {
			if _, err := suggestion.NewAgentKey(key); !errors.Is(err, suggestion.ErrAgentKey) {
				t.Errorf("NewAgentKey(%q) error = %v, want %v", key, err, suggestion.ErrAgentKey)
			}
		})
	}
}

func TestActionOf(t *testing.T) {
	for _, action := range []suggestion.Action{suggestion.ReviewPerformanceReport, suggestion.ReviewAllocation} {
		t.Run("should know the action "+action.Code(), func(t *testing.T) {
			if got, err := suggestion.ActionOf(action.Code()); err != nil || got != action {
				t.Errorf("ActionOf(%q) = %v, %v, want %v", action.Code(), got, err, action)
			}
		})
	}
	for _, code := range []string{"buy", "sell", "transfer", "rebalance_now", ""} {
		t.Run("should know no action outside the closed list, such as "+code, func(t *testing.T) {
			if _, err := suggestion.ActionOf(code); !errors.Is(err, suggestion.ErrAction) {
				t.Errorf("ActionOf(%q) error = %v, want %v", code, err, suggestion.ErrAction)
			}
		})
	}
}

func TestNatureOf(t *testing.T) {
	tests := []struct {
		name   string
		code   string
		want   suggestion.Nature
		advice bool
	}{
		{"should know organization, which is no advice", "organization", suggestion.Organization, false},
		{"should know investment advice", "investment_advice", suggestion.InvestmentAdvice, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := suggestion.NatureOf(tt.code)
			if err != nil || got != tt.want || got.IsAdvice() != tt.advice {
				t.Errorf("NatureOf(%q) = %v, %v, want %v", tt.code, got, err, tt.want)
			}
		})
	}
	t.Run("should know no other nature", func(t *testing.T) {
		if _, err := suggestion.NatureOf("consulting"); !errors.Is(err, suggestion.ErrNature) {
			t.Errorf("NatureOf(consulting) error = %v, want %v", err, suggestion.ErrNature)
		}
	})
}

func TestAdvicePolicy(t *testing.T) {
	tests := []struct {
		name         string
		policy       suggestion.AdvicePolicy
		organization bool
		advice       bool
	}{
		{"should permit organization and refuse investment advice while advice is disabled", suggestion.AdviceDisabled{}, true, false},
		{"should permit organization and investment advice to the operator", suggestion.AdviceToOperator{}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := []bool{suggestion.Organization.PermittedBy(tt.policy), suggestion.InvestmentAdvice.PermittedBy(tt.policy), tt.policy.AllowsAdvice()}
			want := []bool{tt.organization, tt.advice, tt.advice}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("%T permits (-want +got):\n%s", tt.policy, diff)
			}
		})
	}
}

func TestNewRationale(t *testing.T) {
	t.Run("should keep the text and the checked points in order", func(t *testing.T) {
		var got [][2]string
		rationale.Points().Each(func(p suggestion.CheckedPoint) { got = append(got, [2]string{p.Label(), p.Value()}) })

		want := [][2]string{{"Janela", "2026-11-11 a 2026-12-11"}, {"Retorno da carteira", "0,42%"}}
		if diff := cmp.Diff(want, got); diff != "" || rationale.Text() == "" {
			t.Errorf("Points() mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should refuse a rationale without text", func(t *testing.T) {
		if _, err := suggestion.NewRationale("  "); !errors.Is(err, suggestion.ErrRationale) {
			t.Errorf("NewRationale(blank) error = %v, want %v", err, suggestion.ErrRationale)
		}
	})
	for _, point := range [][2]string{{"", "0,42%"}, {"Janela", " "}} {
		t.Run("should refuse a checked point without a label or a value, such as "+point[0]+point[1], func(t *testing.T) {
			if _, err := suggestion.NewCheckedPoint(point[0], point[1]); !errors.Is(err, suggestion.ErrRationale) {
				t.Errorf("NewCheckedPoint(%q, %q) error = %v, want %v", point[0], point[1], err, suggestion.ErrRationale)
			}
		})
	}
}

func TestNewOrigin(t *testing.T) {
	tests := []struct {
		name       string
		eventID    uuid.UUID
		eventName  string
		occurredAt time.Time
	}{
		{"should refuse an origin without the id of the event", uuid.Nil, "PositionRecorded", suggestedAt},
		{"should refuse an origin without the name of the event", uuid.New(), " ", suggestedAt},
		{"should refuse an origin without the time of the event", uuid.New(), "PositionRecorded", time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := suggestion.NewOrigin(tt.eventID, tt.eventName, tt.occurredAt); !errors.Is(err, suggestion.ErrOrigin) {
				t.Errorf("NewOrigin() error = %v, want %v", err, suggestion.ErrOrigin)
			}
		})
	}
}

func TestNewValidity(t *testing.T) {
	for _, length := range []time.Duration{0, -time.Hour} {
		t.Run("should refuse a validity that is not positive, such as "+length.String(), func(t *testing.T) {
			if _, err := suggestion.NewValidity(length); !errors.Is(err, suggestion.ErrValidity) {
				t.Errorf("NewValidity(%v) error = %v, want %v", length, err, suggestion.ErrValidity)
			}
		})
	}
	t.Run("should last a week by default", func(t *testing.T) {
		if got := suggestion.DefaultValidity(); got != week {
			t.Errorf("DefaultValidity() = %v, want a week", got)
		}
	})
}

func TestStatusFilterOf(t *testing.T) {
	open := suggested()
	accepted := suggested()
	must(struct{}{}, accept(accepted, ana, suggestedAt.Add(time.Hour)))
	all := suggestion.NewSuggestions(open, accepted)
	now := suggestedAt.Add(time.Hour)

	tests := []struct {
		name string
		code string
		now  time.Time
		want int
	}{
		{"should admit every status with no filter", "", now, 2},
		{"should admit only the suggested ones", "suggested", now, 1},
		{"should admit only the accepted ones", "accepted", now, 1},
		{"should admit no declined one when none was declined", "declined", now, 0},
		{"should not admit as suggested one past its validity", "suggested", expiresAt, 0},
		{"should admit as expired one past its validity", "expired", expiresAt, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter := must(suggestion.StatusFilterOf(tt.code))
			if got := all.InStatusOn(filter, tt.now).Count(); got != tt.want {
				t.Errorf("InStatusOn(%q).Count() = %d, want %d", tt.code, got, tt.want)
			}
		})
	}
	t.Run("should refuse a status that does not exist", func(t *testing.T) {
		if _, err := suggestion.StatusFilterOf("pending"); !errors.Is(err, suggestion.ErrStatus) {
			t.Errorf("StatusFilterOf(pending) error = %v, want %v", err, suggestion.ErrStatus)
		}
	})
}

func TestSuggestionsExpireOn(t *testing.T) {
	t.Run("should expire every unanswered suggestion past its validity and record one event each", func(t *testing.T) {
		accepted := suggested()
		must(struct{}{}, accept(accepted, ana, suggestedAt.Add(time.Hour)))
		accepted.RecordedEvents()
		all := suggestion.NewSuggestions(suggested(), suggested(), accepted)

		all.ExpireOn(expiresAt)

		if diff := cmp.Diff([]string{"SuggestionExpired", "SuggestionExpired"}, eventNames(all.RecordedEvents())); diff != "" {
			t.Errorf("RecordedEvents() mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestIsRepetition(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"should take a suggestion from the same event as a repetition", suggestion.ErrAlreadySuggested, true},
		{"should take the same action awaiting an answer as a repetition", fmt.Errorf("add: %w", suggestion.ErrAwaitingAnswer), true},
		{"should take no other error as a repetition", suggestion.ErrAdviceDisabled, false},
		{"should take no error as a repetition", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := suggestion.IsRepetition(tt.err); got != tt.want {
				t.Errorf("IsRepetition(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
