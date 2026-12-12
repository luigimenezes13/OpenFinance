// Package centralbank reads the CDI from the time series system (SGS) of the
// Banco Central do Brasil. Its decimals and its date format do not leave this
// package.
package centralbank

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

const (
	cdiPath       = "/dados/serie/bcdata.sgs.12/dados"
	brazilianDate = "02/01/2006"
	yearsPerAsk   = 10
)

// CDI is the series 12 of the SGS: the daily rate of the CDI in percent, one
// per business day. It is safe for concurrent use.
type CDI struct {
	baseURL string
	http    *http.Client
}

var _ benchmark.Benchmark = (*CDI)(nil)

func NewCDI(baseURL string) *CDI {
	return &CDI{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *CDI) Name() string { return "CDI" }

// DailyRates asks for at most ten years at a time, the longest range the SGS
// answers.
func (c *CDI) DailyRates(ctx context.Context, period shared.DateRange) (benchmark.DailyRates, error) {
	var rates []benchmark.DailyRate
	for _, asked := range partsOf(period) {
		read, err := c.read(ctx, asked)
		if err != nil {
			return benchmark.DailyRates{}, fmt.Errorf("%w: centralbank: %w", benchmark.ErrUnavailable, err)
		}
		rates = append(rates, read...)
	}
	return benchmark.NewDailyRates(rates...), nil
}

// part is the days of one request, both included.
type part struct {
	from shared.Date
	to   shared.Date
}

func partsOf(period shared.DateRange) []part {
	var parts []part
	for from := period.From(); !from.After(period.To()); {
		next := part{from: from, to: lastDayOfPart(from, period)}
		parts = append(parts, next)
		from = next.to.AddDays(1)
	}
	return parts
}

func lastDayOfPart(from shared.Date, period shared.DateRange) shared.Date {
	tenYearsLater := shared.DateOf(from.Time().AddDate(yearsPerAsk, 0, -1))
	if tenYearsLater.Before(period.To()) {
		return tenYearsLater
	}
	return period.To()
}

func (c *CDI) read(ctx context.Context, asked part) ([]benchmark.DailyRate, error) {
	query := url.Values{
		"formato":     {"json"},
		"dataInicial": {asked.from.Time().Format(brazilianDate)},
		"dataFinal":   {asked.to.Time().Format(brazilianDate)},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+cdiPath+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	status, body, err := c.send(request)
	if err != nil {
		return nil, err
	}
	return answerOf(status, body)
}

func (c *CDI) send(request *http.Request) (int, []byte, error) {
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, body, err
}
