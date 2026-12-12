package centralbank_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/centralbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func date(year int, month time.Month, day int) shared.Date {
	return shared.DateOf(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func period(from, to shared.Date) shared.DateRange {
	return must(shared.NewDateRange(from, to))
}

type published struct {
	Day  string
	Rate shared.Rate
}

func publishedOf(rates benchmark.DailyRates) []published {
	var got []published
	rates.Each(func(r benchmark.DailyRate) { got = append(got, published{r.Day().String(), r.Rate()}) })
	return got
}

// centralBank answers every request with status and body, and remembers the
// path and query of each request.
type centralBank struct {
	mutex     sync.Mutex
	requested []string
}

func (b *centralBank) start(t *testing.T, status int, body string) *centralbank.CDI {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mutex.Lock()
		b.requested = append(b.requested, r.URL.Path+"?"+r.URL.RawQuery)
		b.mutex.Unlock()
		w.Header().Set("Location", "http://example.invalid/")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return centralbank.NewCDI(server.URL)
}

func TestCDIDailyRates(t *testing.T) {
	t.Run("should read the daily rates in percent exactly and ask for the period", func(t *testing.T) {
		bank := &centralBank{}
		cdi := bank.start(t, http.StatusOK, `[{"data":"01/12/2026","valor":"0.050788"},{"data":"02/12/2026","valor":"0.040168"}]`)

		got, err := cdi.DailyRates(t.Context(), period(date(2026, time.December, 1), date(2026, time.December, 4)))
		if err != nil {
			t.Fatalf("DailyRates() error = %v", err)
		}
		want := []published{
			{"2026-12-01", must(shared.NewRate(50788, 100_000_000))},
			{"2026-12-02", must(shared.NewRate(40168, 100_000_000))},
		}
		if diff := cmp.Diff(want, publishedOf(got)); diff != "" {
			t.Errorf("DailyRates() mismatch (-want +got):\n%s", diff)
		}
		wantRequested := []string{"/dados/serie/bcdata.sgs.12/dados?dataFinal=04%2F12%2F2026&dataInicial=01%2F12%2F2026&formato=json"}
		if diff := cmp.Diff(wantRequested, bank.requested); diff != "" {
			t.Errorf("requests mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should ask for at most ten years at a time", func(t *testing.T) {
		bank := &centralBank{}
		cdi := bank.start(t, http.StatusOK, `[]`)

		if _, err := cdi.DailyRates(t.Context(), period(date(2010, time.March, 15), date(2026, time.December, 11))); err != nil {
			t.Fatalf("DailyRates() error = %v", err)
		}
		want := []string{
			"/dados/serie/bcdata.sgs.12/dados?dataFinal=14%2F03%2F2020&dataInicial=15%2F03%2F2010&formato=json",
			"/dados/serie/bcdata.sgs.12/dados?dataFinal=11%2F12%2F2026&dataInicial=15%2F03%2F2020&formato=json",
		}
		if diff := cmp.Diff(want, bank.requested); diff != "" {
			t.Errorf("requests mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should name the benchmark CDI", func(t *testing.T) {
		if got := centralbank.NewCDI("http://bcb.invalid").Name(); got != "CDI" {
			t.Errorf("Name() = %q, want CDI", got)
		}
	})
}

func TestCDIDailyRatesWithoutData(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"should read a 404 as a period without published rates", http.StatusNotFound, `{"erro":{"statusCode":404,"detail":"Value(s) not found"}}`},
		{"should read an error object of status 404 as a period without published rates", http.StatusOK, `{"erro":{"statusCode":404,"detail":"Value(s) not found"}}`},
		{"should read an empty list as a period without published rates", http.StatusOK, `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cdi := (&centralBank{}).start(t, tt.status, tt.body)
			got, err := cdi.DailyRates(t.Context(), period(date(2026, time.December, 12), date(2026, time.December, 13)))
			if err != nil {
				t.Fatalf("DailyRates() error = %v", err)
			}
			if published := publishedOf(got); len(published) != 0 {
				t.Errorf("DailyRates() = %v, want none", published)
			}
		})
	}
}

func TestCDIDailyRatesUnavailable(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"should report a server error as unavailable", http.StatusInternalServerError, `oops`},
		{"should report a rate limit as unavailable", http.StatusTooManyRequests, ``},
		{"should report a refused range as unavailable", http.StatusBadRequest, `{"erro":{"statusCode":400}}`},
		{"should not follow a redirect", http.StatusFound, ``},
		{"should report an answer that is not JSON as unavailable", http.StatusOK, `<html>`},
		{"should report an error object of another status as unavailable", http.StatusOK, `{"erro":{"statusCode":500}}`},
		{"should report a day it cannot read as unavailable", http.StatusOK, `[{"data":"2026-12-01","valor":"0.050788"}]`},
		{"should report a rate it cannot read as unavailable", http.StatusOK, `[{"data":"01/12/2026","valor":"0,050788"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cdi := (&centralBank{}).start(t, tt.status, tt.body)
			_, err := cdi.DailyRates(t.Context(), period(date(2026, time.December, 1), date(2026, time.December, 4)))
			if !errors.Is(err, benchmark.ErrUnavailable) {
				t.Errorf("DailyRates() error = %v, want ErrUnavailable", err)
			}
		})
	}
	t.Run("should report a server that does not answer as unavailable", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		_, err := centralbank.NewCDI(server.URL).DailyRates(t.Context(), period(date(2026, time.December, 1), date(2026, time.December, 4)))
		if !errors.Is(err, benchmark.ErrUnavailable) {
			t.Errorf("DailyRates() error = %v, want ErrUnavailable", err)
		}
	})
}
