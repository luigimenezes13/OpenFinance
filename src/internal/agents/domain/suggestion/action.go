package suggestion

import "fmt"

// Action is what the user is invited to do, from a closed list. No action of
// the list is an order, a movement of money or a promise of return: each one
// is to look at something.
type Action struct {
	code string
}

var (
	ReviewPerformanceReport = Action{code: "review_performance_report"}
	ReviewAllocation        = Action{code: "review_allocation"}
)

var actions = map[string]Action{
	ReviewPerformanceReport.code: ReviewPerformanceReport,
	ReviewAllocation.code:        ReviewAllocation,
}

func ActionOf(code string) (Action, error) {
	action, known := actions[code]
	if !known {
		return Action{}, fmt.Errorf("%w: %q", ErrAction, code)
	}
	return action, nil
}

func (a Action) Code() string { return a.code }

func (a Action) String() string { return a.code }

func (a Action) isKnown() bool { return a.code != "" }
