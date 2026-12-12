package benchmark

import (
	"maps"
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// DailyRate is the rate of one day: 0.00050788 is 0.050788% in that day.
type DailyRate struct {
	day  shared.Date
	rate shared.Rate
}

func NewDailyRate(day shared.Date, rate shared.Rate) DailyRate {
	return DailyRate{day: day, rate: rate}
}

func (r DailyRate) Day() shared.Date { return r.day }

func (r DailyRate) Rate() shared.Rate { return r.rate }

func (r DailyRate) isBetween(from, to shared.Date) bool {
	return r.day.After(from) && !r.day.After(to)
}

// DailyRates are the published rates, one per day, in day order.
type DailyRates struct {
	rates []DailyRate
}

// NewDailyRates orders rates by day. When a day comes twice, the last one
// given stays.
func NewDailyRates(rates ...DailyRate) DailyRates {
	byDay := map[shared.Date]DailyRate{}
	for _, r := range rates {
		byDay[r.day] = r
	}
	ordered := slices.Collect(maps.Values(byDay))
	slices.SortFunc(ordered, compareDays)
	return DailyRates{rates: ordered}
}

func compareDays(a, b DailyRate) int {
	return a.day.Time().Compare(b.day.Time())
}

// Factor is how much one real grows over the days after from up to and
// including to: the product of 1 + rate of each published day d with
// from < d <= to. It is 1 when no day of the interval was published.
func (r DailyRates) Factor(from, to shared.Date) shared.Rate {
	return r.ScaledFactor(shared.OneRate(), from, to)
}

// ScaledFactor is Factor with each daily rate taken at share of itself: the
// product of 1 + rate x share of each published day d with from < d <= to. A
// share of 1.1 is 110% of the benchmark, compounded day by day.
func (r DailyRates) ScaledFactor(share shared.Rate, from, to shared.Date) shared.Rate {
	factor := shared.OneRate()
	for _, published := range r.between(from, to) {
		factor = factor.Multiply(shared.OneRate().Add(published.rate.Multiply(share)))
	}
	return factor
}

// LastPublished is the last day after from, up to and including to, that has
// a published rate.
func (r DailyRates) LastPublished(from, to shared.Date) (shared.Date, bool) {
	published := r.between(from, to)
	if len(published) == 0 {
		return shared.Date{}, false
	}
	return published[len(published)-1].day, true
}

func (r DailyRates) Each(visit func(DailyRate)) {
	for _, published := range r.rates {
		visit(published)
	}
}

func (r DailyRates) between(from, to shared.Date) []DailyRate {
	var found []DailyRate
	for _, published := range r.rates {
		if published.isBetween(from, to) {
			found = append(found, published)
		}
	}
	return found
}
