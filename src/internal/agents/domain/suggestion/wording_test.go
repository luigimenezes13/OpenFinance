package suggestion_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

var benchmarkRationale = must(suggestion.NewRationale("Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%.",
	must(suggestion.NewCheckedPoint("Janela", "01/11/2026 a 01/12/2026")),
	must(suggestion.NewCheckedPoint("Retorno da carteira", "-0,42%")),
	must(suggestion.NewCheckedPoint("Retorno do CDI", "1,01%")),
	must(suggestion.NewCheckedPoint("CDI publicado até", "30/11/2026")),
))

func pointsOf(r suggestion.Rationale) [][2]string {
	var points [][2]string
	r.Points().Each(func(point suggestion.CheckedPoint) {
		points = append(points, [2]string{point.Label(), point.Value()})
	})
	return points
}

func TestRationaleReworded(t *testing.T) {
	accepted := []struct {
		name string
		text string
		want string
	}{
		{"should accept a clean text that cites no number", "A carteira ficou abaixo do CDI no período.", "A carteira ficou abaixo do CDI no período."},
		{
			"should accept the percentages and the dates of the checked points",
			"Entre 01/11/2026 e 01/12/2026 a carteira rendeu -0,42% e o CDI rendeu 1,01%, com o CDI publicado até 30/11/2026.",
			"Entre 01/11/2026 e 01/12/2026 a carteira rendeu -0,42% e o CDI rendeu 1,01%, com o CDI publicado até 30/11/2026.",
		},
		{"should accept a percentage written with a space before the sign", "O CDI rendeu 1,01 % no período.", "O CDI rendeu 1,01 % no período."},
		{"should trim the spaces around the text", "  A carteira rendeu -0,42%.\n", "A carteira rendeu -0,42%."},
		{"should accept a word that only looks like a stem, such as investimentos", "Os seus investimentos renderam -0,42% e o CDI 1,01%.", "Os seus investimentos renderam -0,42% e o CDI 1,01%."},
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			got, err := benchmarkRationale.Reworded(tt.text)

			if err != nil {
				t.Fatalf("Reworded(%q) error = %v, want nil", tt.text, err)
			}
			if got.Text() != tt.want {
				t.Errorf("Text() = %q, want %q", got.Text(), tt.want)
			}
			if diff := cmp.Diff(pointsOf(benchmarkRationale), pointsOf(got)); diff != "" {
				t.Errorf("checked points changed (-want +got):\n%s", diff)
			}
		})
	}

	refused := []struct {
		name string
		text string
		want error
	}{
		{"should refuse a blank text", "  \n ", suggestion.ErrWordingBlank},
		{"should refuse a text longer than 400 characters", strings.Repeat("á", 401), suggestion.ErrWordingTooLong},
		{"should refuse a text of two paragraphs", "A carteira ficou abaixo do CDI.\n\nO relatório mostra o período.", suggestion.ErrWordingParagraphs},
		{"should refuse a text broken in two lines", "A carteira ficou abaixo do CDI.\nO relatório mostra o período.", suggestion.ErrWordingParagraphs},
		{"should refuse an invented percentage", "A carteira rendeu 0,50% no período.", suggestion.ErrWordingNumbers},
		{"should refuse a percentage with the sign it does not have", "A carteira rendeu 0,42% no período.", suggestion.ErrWordingNumbers},
		{"should refuse an invented date", "Desde 15/10/2026 a carteira ficou abaixo do CDI.", suggestion.ErrWordingNumbers},
		{"should refuse a number of days the points do not carry", "Nos últimos 30 dias a carteira ficou abaixo do CDI.", suggestion.ErrWordingNumbers},
		{"should refuse an amount of money", "A carteira rendeu R$ 1.000,00 a menos que o CDI.", suggestion.ErrWordingNumbers},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := benchmarkRationale.Reworded(tt.text); !errors.Is(err, tt.want) || !errors.Is(err, suggestion.ErrWording) {
				t.Errorf("Reworded(%q) error = %v, want %v", tt.text, err, tt.want)
			}
		})
	}
	t.Run("should accept exactly 400 characters", func(t *testing.T) {
		if _, err := benchmarkRationale.Reworded(strings.Repeat("á", 400)); err != nil {
			t.Errorf("Reworded() error = %v, want nil", err)
		}
	})
}

func TestRationaleRewordedRefusesRecommendation(t *testing.T) {
	for _, text := range []string{
		"Compre um CDB.",
		"Vale COMPRAR mais.",
		"Talvez comprar seja bom.",
		"Venda a posição.",
		"Vender agora pode ser melhor.",
		"Vende-se a posição.",
		"Venda-se tudo.",
		"Invista no CDI.",
		"Vale investir mais.",
		"Você investe pouco.",
		"Resgate o fundo.",
		"Vale resgatar o fundo.",
		"Aplique no CDI.",
		"Vale aplicar no CDI.",
		"Aplica no CDI.",
		"Recomendo rever a carteira.",
		"Recomendamos rever a carteira.",
		"Nós recomendaríamos olhar.",
		"A RECOMENDAÇÃO é olhar.",
		"Sugiro rever a carteira.",
		"Sugerimos rever a carteira.",
		"Sugerimos que você reveja a carteira.",
		"Vale sugerir que você reveja a carteira.",
		"Você deveria rever a carteira.",
		"Você deve vender.",
		"Você DEVE rever a carteira.",
	} {
		t.Run("should refuse the recommendation in "+text, func(t *testing.T) {
			if _, err := benchmarkRationale.Reworded(text); !errors.Is(err, suggestion.ErrWordingRecommends) {
				t.Errorf("Reworded(%q) error = %v, want %v", text, err, suggestion.ErrWordingRecommends)
			}
		})
	}
}
