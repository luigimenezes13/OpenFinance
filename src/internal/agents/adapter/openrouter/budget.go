package openrouter

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// MaxCalls is the ceiling of calls per process run. The configuration may
// only lower it: the budget refuses to be built above it.
const MaxCalls = 20

var (
	ErrCallLimit       = fmt.Errorf("openrouter: the call limit must be an integer from 1 to %d", MaxCalls)
	ErrBudgetExhausted = errors.New("openrouter: call budget exhausted")
)

// CallBudget is how many requests the process may still send to OpenRouter.
// Every attempt spends one, the fallback included, and nothing gives one
// back. It is safe for concurrent use.
type CallBudget struct {
	remaining atomic.Int64
}

func NewCallBudget(limit int) (*CallBudget, error) {
	if limit < 1 || limit > MaxCalls {
		return nil, ErrCallLimit
	}
	budget := &CallBudget{}
	budget.remaining.Store(int64(limit))
	return budget, nil
}

func (b *CallBudget) spend() error {
	if b.remaining.Add(-1) < 0 {
		return ErrBudgetExhausted
	}
	return nil
}
