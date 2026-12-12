package fee

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// HighWaterMark is the index of the portfolio at the last assessment that
// found a fee, and its day. Kept exact, because every later semester
// compounds the benchmark over it.
type HighWaterMark struct {
	index shared.Rate
	day   shared.Date
}

func NewHighWaterMark(index shared.Rate, day shared.Date) (HighWaterMark, error) {
	if !index.IsPositive() {
		return HighWaterMark{}, ErrHighWaterMark
	}
	return HighWaterMark{index: index, day: day}, nil
}

// FirstHighWaterMark is the mark of an investor never assessed: index 1, the
// quota of the portfolio on its first tracked day.
func FirstHighWaterMark(trackedSince shared.Date) HighWaterMark {
	return HighWaterMark{index: shared.OneRate(), day: trackedSince}
}

func (m HighWaterMark) Index() shared.Rate { return m.index }

func (m HighWaterMark) Day() shared.Date { return m.day }

// after is the mark that the next semester has to beat. It rises to the end
// of this semester only when a fee was found; otherwise it stays, so a
// semester below the mark charges nothing until the loss is recovered (Res.
// CVM 175, Anexo I, art. 28, §§ 2º e 3º). It rises even though nothing is
// charged, so the simulation is the same arithmetic that would apply if it
// were.
func (m HighWaterMark) after(calculated shared.Money, end performance.Point) HighWaterMark {
	if !calculated.IsPositive() {
		return m
	}
	return HighWaterMark{index: end.Index(), day: end.Day()}
}
