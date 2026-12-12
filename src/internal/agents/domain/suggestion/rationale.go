package suggestion

import "strings"

// Rationale is why the agent suggests: the text the user reads and the
// points the agent checked to get there.
type Rationale struct {
	text   string
	points CheckedPoints
}

func NewRationale(text string, points ...CheckedPoint) (Rationale, error) {
	if strings.TrimSpace(text) == "" {
		return Rationale{}, ErrRationale
	}
	return Rationale{text: text, points: CheckedPoints{items: points}}, nil
}

func (r Rationale) Text() string { return r.text }

func (r Rationale) Points() CheckedPoints { return r.points }

func (r Rationale) isGiven() bool { return r.text != "" }

// CheckedPoint is one thing the agent verified, such as the return of the
// portfolio in the window, as the user reads it.
type CheckedPoint struct {
	label string
	value string
}

func NewCheckedPoint(label, value string) (CheckedPoint, error) {
	if strings.TrimSpace(label) == "" || strings.TrimSpace(value) == "" {
		return CheckedPoint{}, ErrRationale
	}
	return CheckedPoint{label: label, value: value}, nil
}

func (p CheckedPoint) Label() string { return p.label }

func (p CheckedPoint) Value() string { return p.value }

// CheckedPoints are the points of a rationale, in the order the agent
// checked them.
type CheckedPoints struct {
	items []CheckedPoint
}

func (p CheckedPoints) Each(visit func(CheckedPoint)) {
	for _, point := range p.items {
		visit(point)
	}
}
