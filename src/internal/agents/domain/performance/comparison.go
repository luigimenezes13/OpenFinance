package performance

// Comparison is the return of the portfolio over the window actually
// measured and the return of the benchmark over the same days, compounded
// only on the days it published.
type Comparison struct {
	measured       Window
	portfolio      Return
	benchmarkName  string
	benchmark      Return
	publishedUntil Day
}

// NewComparison has a zero publishedUntil when the benchmark published no
// rate in the window.
func NewComparison(measured Window, portfolio Return, benchmarkName string, benchmark Return, publishedUntil Day) Comparison {
	return Comparison{measured: measured, portfolio: portfolio, benchmarkName: benchmarkName, benchmark: benchmark, publishedUntil: publishedUntil}
}

func (c Comparison) Measured() Window { return c.measured }

func (c Comparison) PortfolioReturn() Return { return c.portfolio }

func (c Comparison) BenchmarkName() string { return c.benchmarkName }

func (c Comparison) BenchmarkReturn() Return { return c.benchmark }

func (c Comparison) BenchmarkPublishedUntil() Day { return c.publishedUntil }

// Covers tells whether the comparison speaks for the whole requested window:
// the portfolio was measured from its first day, not from a later first
// synchronization, and the benchmark published some rate in it. The last
// days of the benchmark may still be unpublished, as it publishes a day late.
func (c Comparison) Covers(requested Window) bool {
	return !c.measured.from.After(requested.from) && !c.publishedUntil.IsZero()
}

func (c Comparison) PortfolioTrailsBenchmark() bool { return c.portfolio.IsBelow(c.benchmark) }
