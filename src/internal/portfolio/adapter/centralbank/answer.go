package centralbank

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var errRefused = errors.New("refused")

type publishedValue struct {
	Day     string `json:"data"`
	Percent string `json:"valor"`
}

type refusal struct {
	Error struct {
		Status int `json:"statusCode"`
	} `json:"erro"`
}

// answerOf reads the answer of the SGS. A period without any published rate
// comes as a 404, sometimes as an error object of status 404: both are an
// empty series, not a failure.
func answerOf(status int, body []byte) ([]benchmark.DailyRate, error) {
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", errRefused, status)
	}
	var values []publishedValue
	if err := json.Unmarshal(body, &values); err != nil {
		return nil, refusalOf(body)
	}
	return ratesOf(values)
}

func refusalOf(body []byte) error {
	var refused refusal
	if err := json.Unmarshal(body, &refused); err != nil {
		return fmt.Errorf("decode answer: %w", err)
	}
	if refused.Error.Status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("%w: error object of status %d", errRefused, refused.Error.Status)
}

func ratesOf(values []publishedValue) ([]benchmark.DailyRate, error) {
	rates := make([]benchmark.DailyRate, len(values))
	for i, value := range values {
		rate, err := value.dailyRate()
		if err != nil {
			return nil, err
		}
		rates[i] = rate
	}
	return rates, nil
}

func (v publishedValue) dailyRate() (benchmark.DailyRate, error) {
	day, err := time.Parse(brazilianDate, v.Day)
	if err != nil {
		return benchmark.DailyRate{}, fmt.Errorf("read day %q: %w", v.Day, err)
	}
	rate, err := shared.ParsePercentage(v.Percent)
	if err != nil {
		return benchmark.DailyRate{}, fmt.Errorf("read rate of %s: %w", v.Day, err)
	}
	return benchmark.NewDailyRate(shared.DateOf(day), rate), nil
}
