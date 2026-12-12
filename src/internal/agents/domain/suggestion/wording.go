package suggestion

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxWordingLength = 400

// Reworded is the same rationale told by another text, with the same checked
// points. The text usually comes from a language model and is not trusted: it
// replaces the text of the rule only when it passes every rule of the guard.
// The guard keeps out a blank or long text, more than one paragraph, the
// vocabulary of recommendation, and any number the checked points do not
// carry, so the model can neither advise nor invent a figure. The error wraps
// ErrWording and names the rule that failed.
func (r Rationale) Reworded(text string) (Rationale, error) {
	candidate := strings.TrimSpace(text)
	for _, rule := range wordingGuard {
		if err := rule(candidate, r.points); err != nil {
			return Rationale{}, err
		}
	}
	return Rationale{text: candidate, points: r.points}, nil
}

type wordingRule func(candidate string, points CheckedPoints) error

var wordingGuard = []wordingRule{notBlank, withinLength, singleParagraph, noRecommendation, onlyCheckedNumbers}

func notBlank(candidate string, _ CheckedPoints) error {
	if candidate == "" {
		return ErrWordingBlank
	}
	return nil
}

func withinLength(candidate string, _ CheckedPoints) error {
	if utf8.RuneCountInString(candidate) > maxWordingLength {
		return ErrWordingTooLong
	}
	return nil
}

func singleParagraph(candidate string, _ CheckedPoints) error {
	if strings.ContainsAny(candidate, "\n\r") {
		return ErrWordingParagraphs
	}
	return nil
}

// numberPattern finds a number as the rules write it: an optional sign and
// digits joined by commas, dots or slashes, so a percentage and a date are
// one number each.
var numberPattern = regexp.MustCompile(`-?\d+(?:[.,/]\d+)*`)

func onlyCheckedNumbers(candidate string, points CheckedPoints) error {
	checked := points.numbers()
	invented := func(cited string) bool { return !slices.Contains(checked, cited) }
	if slices.ContainsFunc(numberPattern.FindAllString(candidate, -1), invented) {
		return ErrWordingNumbers
	}
	return nil
}

func (p CheckedPoints) numbers() []string {
	var numbers []string
	for _, point := range p.items {
		numbers = append(numbers, numberPattern.FindAllString(point.value, -1)...)
	}
	return numbers
}
