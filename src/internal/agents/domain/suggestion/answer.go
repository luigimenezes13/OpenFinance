package suggestion

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/user"
)

// Answer is who answered a suggestion and when. The zero value is no answer.
type Answer struct {
	by user.ID
	at time.Time
}

func NewAnswer(by user.ID, at time.Time) Answer {
	return Answer{by: by, at: at}
}

func (a Answer) By() user.ID { return a.by }

func (a Answer) At() time.Time { return a.at }

func (a Answer) IsGiven() bool { return !a.at.IsZero() }
