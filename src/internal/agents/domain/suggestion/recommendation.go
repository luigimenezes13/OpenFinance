package suggestion

import (
	"slices"
	"strings"
	"unicode"
)

// stem is a piece of the vocabulary of recommendation, matched against the
// words of a text with no case and no accent.
type stem struct {
	words string
	match func(words, stem string) bool
}

func (s stem) foundIn(words string) bool { return s.match(words, s.words) }

func beginning(words, stem string) bool { return strings.Contains(words, " "+stem) }

func whole(words, stem string) bool { return strings.Contains(words, " "+stem+" ") }

// recommendation is buying, selling, investing, redeeming, applying,
// recommending and telling the user what to do, with their common
// inflections. A stem that would also begin an innocent word, such as
// "investimento" or "aplicação", is listed by the inflections themselves.
var recommendation = []stem{
	{"compra", beginning}, {"compre", whole}, {"comprem", whole}, {"comprou", beginning}, {"comprando", beginning},
	{"vend", beginning},
	{"investir", beginning}, {"invist", beginning}, {"investe", beginning}, {"investindo", beginning}, {"investiu", beginning}, {"investimos", whole},
	{"resgat", beginning},
	{"aplicar", beginning}, {"apliqu", beginning}, {"aplica", whole}, {"aplicam", whole}, {"aplicando", beginning}, {"aplicou", beginning}, {"aplicamos", whole},
	{"recomend", beginning},
	{"sugiro", beginning}, {"sugerimos", beginning}, {"sugerir que voce", beginning}, {"sugere que voce", beginning},
	{"deveri", beginning}, {"voce deve", beginning},
}

func noRecommendation(candidate string, _ CheckedPoints) error {
	words := wordsOf(candidate)
	if slices.ContainsFunc(recommendation, func(s stem) bool { return s.foundIn(words) }) {
		return ErrWordingRecommends
	}
	return nil
}

var withoutAccents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

// wordsOf is the text in lower case with no accent, its words separated by
// one space and the whole wrapped in spaces, so a stem can be matched at the
// beginning of a word.
func wordsOf(text string) string {
	plain := withoutAccents.Replace(strings.ToLower(text))
	return " " + strings.Join(strings.FieldsFunc(plain, isSeparator), " ") + " "
}

func isSeparator(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
