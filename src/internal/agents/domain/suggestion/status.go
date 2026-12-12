package suggestion

import "fmt"

// Status is where a suggestion is: suggested, waiting for an answer, or one
// of the three final ones, which never change.
type Status struct {
	code string
}

var (
	StatusSuggested = Status{code: "suggested"}
	StatusAccepted  = Status{code: "accepted"}
	StatusDeclined  = Status{code: "declined"}
	StatusExpired   = Status{code: "expired"}
)

var states = map[Status]state{
	StatusSuggested: suggested{},
	StatusAccepted:  accepted{},
	StatusDeclined:  declined{},
	StatusExpired:   expired{},
}

func StatusOf(code string) (Status, error) {
	status := Status{code: code}
	if _, known := states[status]; !known {
		return Status{}, fmt.Errorf("%w: %q", ErrStatus, code)
	}
	return status, nil
}

func (s Status) Code() string { return s.code }

func (s Status) String() string { return s.code }

func stateOf(status Status) (state, error) {
	current, known := states[status]
	if !known {
		return nil, fmt.Errorf("%w: %q", ErrStatus, status.code)
	}
	return current, nil
}

// StatusFilter admits the suggestions of one status, or of any.
type StatusFilter struct {
	admits func(Status) bool
}

func anyStatus(Status) bool { return true }

// StatusFilterOf reads the filter of a listing: no code admits every status.
func StatusFilterOf(code string) (StatusFilter, error) {
	if code == "" {
		return StatusFilter{admits: anyStatus}, nil
	}
	wanted, err := StatusOf(code)
	if err != nil {
		return StatusFilter{}, err
	}
	return StatusFilter{admits: func(status Status) bool { return status == wanted }}, nil
}
