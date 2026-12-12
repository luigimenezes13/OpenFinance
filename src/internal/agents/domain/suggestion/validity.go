package suggestion

import "time"

const defaultValidity = 7 * 24 * time.Hour

// Validity is how long a suggestion waits for an answer.
type Validity struct {
	length time.Duration
}

func NewValidity(length time.Duration) (Validity, error) {
	if length <= 0 {
		return Validity{}, ErrValidity
	}
	return Validity{length: length}, nil
}

// DefaultValidity is a week.
func DefaultValidity() Validity { return Validity{length: defaultValidity} }

func (v Validity) endsAfter(start time.Time) time.Time { return start.Add(v.length) }

func (v Validity) isGiven() bool { return v.length > 0 }
