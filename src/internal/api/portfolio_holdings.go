package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type portfolioHolding struct {
	ID              uuid.UUID `json:"id"`
	ConnectionID    uuid.UUID `json:"connection_id"`
	InstitutionName string    `json:"institution_name"`
	Name            string    `json:"name"`
	Kind            string    `json:"kind"`
	Currency        string    `json:"currency"`
	AsOf            *string   `json:"as_of"`
	Gross           int64     `json:"gross"`
	Net             int64     `json:"net"`
	Taxes           int64     `json:"taxes"`
}

func newPortfolioHolding(h view.Holding) portfolioHolding {
	return portfolioHolding{h.ID, h.ConnectionID, h.InstitutionName, h.Name, h.Kind, h.Currency, orNull(dateOnly(h.AsOf)), h.Gross, h.Net, h.Taxes}
}

func dateOnly(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

type institutionTotal struct {
	InstitutionName string `json:"institution_name"`
	Currency        string `json:"currency"`
	Net             int64  `json:"net"`
}

type kindTotal struct {
	Kind     string `json:"kind"`
	Currency string `json:"currency"`
	Net      int64  `json:"net"`
}

type currencyTotal struct {
	Currency string `json:"currency"`
	Net      int64  `json:"net"`
}

func converted[From, To any](items []From, convert func(From) To) []To {
	out := make([]To, len(items))
	for i, item := range items {
		out[i] = convert(item)
	}
	return out
}

func (s *Server) consolidatedPortfolio(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	portfolio, err := s.portfolio.Consolidator.Consolidate(r.Context(), investor)
	if err != nil {
		return err
	}
	type allTotals struct {
		ByInstitution []institutionTotal `json:"by_institution"`
		ByKind        []kindTotal        `json:"by_kind"`
		ByCurrency    []currencyTotal    `json:"by_currency"`
	}
	return writeJSON(w, http.StatusOK, struct {
		Holdings []portfolioHolding `json:"holdings"`
		Totals   allTotals          `json:"totals"`
	}{
		converted(portfolio.Holdings, newPortfolioHolding),
		allTotals{
			converted(portfolio.ByInstitution, func(s view.Subtotal) institutionTotal { return institutionTotal{s.Label, s.Currency, s.Net} }),
			converted(portfolio.ByKind, func(s view.Subtotal) kindTotal { return kindTotal{s.Label, s.Currency, s.Net} }),
			converted(portfolio.ByCurrency, func(s view.Subtotal) currencyTotal { return currencyTotal{s.Currency, s.Net} }),
		},
	})
}
