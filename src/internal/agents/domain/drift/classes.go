package drift

import "slices"

// ClassDrift is the share of the portfolio in one asset class, the reference
// share of the risk profile, and the difference: current minus reference.
type ClassDrift struct {
	class      AssetClass
	current    Share
	target     Share
	difference Share
}

func NewClassDrift(class AssetClass, current, target, difference Share) ClassDrift {
	return ClassDrift{class: class, current: current, target: target, difference: difference}
}

func (c ClassDrift) Class() AssetClass { return c.class }

func (c ClassDrift) CurrentShare() Share { return c.current }

func (c ClassDrift) TargetShare() Share { return c.target }

func (c ClassDrift) Difference() Share { return c.difference }

// IsBeyond tells whether the class is farther than threshold from its
// reference share; exactly at the threshold is not beyond.
func (c ClassDrift) IsBeyond(threshold Share) bool { return c.difference.IsFartherThan(threshold) }

// Classes are class drifts in the order they were measured.
type Classes struct {
	items []ClassDrift
}

func newClasses(items []ClassDrift) Classes { return Classes{items: slices.Clone(items)} }

func (c Classes) Each(visit func(ClassDrift)) {
	for _, class := range c.items {
		visit(class)
	}
}

func (c Classes) IsEmpty() bool { return len(c.items) == 0 }

// Farthest is the class farthest from its reference share, the first one on
// a tie, and the zero ClassDrift when there is none.
func (c Classes) Farthest() ClassDrift {
	farthest := ClassDrift{}
	for _, class := range c.items {
		farthest = fartherOf(farthest, class)
	}
	return farthest
}

func fartherOf(kept, candidate ClassDrift) ClassDrift {
	if candidate.difference.IsFartherThan(kept.difference) {
		return candidate
	}
	return kept
}

func (c Classes) filtered(keep func(ClassDrift) bool) Classes {
	dropped := func(class ClassDrift) bool { return !keep(class) }
	return Classes{items: slices.DeleteFunc(slices.Clone(c.items), dropped)}
}
