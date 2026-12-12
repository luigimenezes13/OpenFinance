package openrouter

import (
	"errors"
	"sync/atomic"
)

var (
	ErrCallLimit       = errors.New("openrouter: the call limit must be a positive integer")
	ErrBudgetExhausted = errors.New("openrouter: call budget exhausted")
)

// CallBudget is how many requests the process may still send to OpenRouter.
// Every attempt spends one, the fallback included, and nothing gives one
// back. It is safe for concurrent use.
type CallBudget struct {
	remaining atomic.Int64
}

func NewCallBudget(limit int) (*CallBudget, error) {
	if limit <= 0 {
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
