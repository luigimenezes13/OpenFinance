package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/persistence"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

const (
	investorProfilePath      = "/v1/portfolio/investor-profile"
	allocationSuggestionPath = "/v1/portfolio/allocation-suggestion"
	boldAnswers              = `{"objective":"growth","emergency_reserve":"yes","horizon":"over_5_years","knowledge":"experienced"}`
	wantAllocationNotice     = "Comparação, por classe de ativo, entre a sua carteira e a alocação de referência do seu perfil de investidor. " +
		"Não é recomendação de compra ou venda de nenhum ativo e não é promessa de retorno."
)

// holdEach records one holding of each kind, worth net on december 11 2026.
func (c portfolioClient) holdEach(investor shared.InvestorID, nets map[holding.Kind]int64) {
	c.t.Helper()
	opened := must(connection.Open(must(connection.NewID(uuid.New())), investor, "mock", uuid.NewString(), "Banco Mock", time.Now()))
	if err := persistence.NewConnections(c.db).Add(c.t.Context(), opened); err != nil {
		c.t.Fatalf("Add() error = %v", err)
	}
	for kind, net := range nets {
		h := must(holding.Open(must(holding.NewID(uuid.New())), investor, opened.ID(), kind.Code(), kind.Code(), kind, shared.BRL))
		c.keep(h, func() error { return h.Record(snapshotOf(december(11), net)) })
	}
}

func TestPortfolioAllocationOn(t *testing.T) {
	c := startPortfolioWithAllocation(t, mockbank.CDI{}, allocationOn)
	c.holdEach(c.investor("ana"), map[holding.Kind]int64{holding.FixedIncome: 50_000, holding.Pension: 10_000, holding.ETF: 40_000})
	boldProfile := map[string]any{
		"objective": "growth", "emergency_reserve": "yes", "horizon": "over_5_years", "knowledge": "experienced",
		"risk_profile": "bold", "assessed_at": "2026-12-11T12:00:00Z", "valid_until": "2028-12-10",
	}

	t.Run("should find no profile before the investor answers the questionnaire", func(t *testing.T) {
		for _, path := range []string{investorProfilePath, allocationSuggestionPath} {
			status, body := c.send("ana", "GET", path, "")
			if status != http.StatusNotFound || errorCode(body) != "investor_profile_not_found" {
				t.Errorf("GET %s = %d %v, want 404 investor_profile_not_found", path, status, body)
			}
		}
	})
	t.Run("should assess the profile from the answers", func(t *testing.T) {
		status, body := c.send("ana", "PUT", investorProfilePath, boldAnswers)
		if status != http.StatusOK {
			t.Fatalf("PUT investor-profile = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(boldProfile, body); diff != "" {
			t.Errorf("PUT investor-profile mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should read the profile that was assessed", func(t *testing.T) {
		status, body := c.send("ana", "GET", investorProfilePath, "")
		if status != http.StatusOK {
			t.Fatalf("GET investor-profile = %d %v, want 200", status, body)
		}
		if diff := cmp.Diff(boldProfile, body); diff != "" {
			t.Errorf("GET investor-profile mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should compare 600.00 of fixed income and 400.00 of variable income to the 35/25/40/0 of a bold investor, without recommending anything", func(t *testing.T) {
		status, body := c.send("ana", "GET", allocationSuggestionPath, "")
		if status != http.StatusOK {
			t.Fatalf("GET allocation-suggestion = %d %v, want 200", status, body)
		}
		class := func(name string, value int64, current, target, difference string, valueDifference int64) map[string]any {
			return map[string]any{
				"class": name, "value": json.Number(strconv.FormatInt(value, 10)), "current_share": current, "target_share": target,
				"share_difference": difference, "value_difference": json.Number(strconv.FormatInt(valueDifference, 10)),
			}
		}
		want := map[string]any{
			"risk_profile": "bold", "currency": "BRL", "total": json.Number("100000"), "left_out_currencies": []any{},
			"classes": []any{
				class("fixed_income", 60_000, "0.60000000", "0.35000000", "0.25000000", 25_000),
				class("funds", 0, "0.00000000", "0.25000000", "-0.25000000", -25_000),
				class("variable_income", 40_000, "0.40000000", "0.40000000", "0.00000000", 0),
				class("other", 0, "0.00000000", "0.00000000", "0.00000000", 0),
			},
			"notice": wantAllocationNotice,
		}
		if diff := cmp.Diff(want, body); diff != "" {
			t.Errorf("GET allocation-suggestion mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("should replace the profile when the investor answers again", func(t *testing.T) {
		status, body := c.send("ana", "PUT", investorProfilePath, `{"objective":"growth","emergency_reserve":"no","horizon":"over_5_years","knowledge":"experienced"}`)
		if status != http.StatusOK || field(body, "risk_profile") != "moderate" || c.count("portfolio_investor_profiles") != 1 {
			t.Errorf("PUT investor-profile again = %d %v with %d rows, want moderate in one row", status, body, c.count("portfolio_investor_profiles"))
		}
	})
	t.Run("should show nothing of it to another investor", func(t *testing.T) {
		status, body := c.send("bia", "GET", investorProfilePath, "")
		if status != http.StatusNotFound || errorCode(body) != "investor_profile_not_found" {
			t.Errorf("GET investor-profile as bia = %d %v, want 404 investor_profile_not_found", status, body)
		}
	})

	refusals := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"should refuse an answer it does not know", `{"objective":"speculate","emergency_reserve":"yes","horizon":"over_5_years","knowledge":"basic"}`, 422, "invalid_investor_profile_answer"},
		{"should refuse a questionnaire left unanswered", `{}`, 422, "invalid_investor_profile_answer"},
		{"should refuse a body that is not JSON", `growth`, 400, "bad_request"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			status, body := c.send("bia", "PUT", investorProfilePath, tt.body)
			if status != tt.wantStatus || errorCode(body) != tt.wantCode {
				t.Errorf("PUT investor-profile %s = %d %v, want %d %s", tt.body, status, body, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestPortfolioAllocationOff(t *testing.T) {
	c := startPortfolio(t)
	routes := []struct {
		method string
		path   string
		body   string
	}{
		{"PUT", investorProfilePath, boldAnswers},
		{"GET", investorProfilePath, ""},
		{"GET", allocationSuggestionPath, ""},
	}
	for _, tt := range routes {
		t.Run("should answer that the feature is disabled to "+tt.method+" "+tt.path, func(t *testing.T) {
			status, body := c.send("ana", tt.method, tt.path, tt.body)
			if status != http.StatusNotFound || errorCode(body) != "feature_disabled" {
				t.Errorf("%s %s = %d %v, want 404 feature_disabled", tt.method, tt.path, status, body)
			}
		})
	}
	t.Run("should store no profile", func(t *testing.T) {
		if got := c.count("portfolio_investor_profiles"); got != 0 {
			t.Errorf("rows of portfolio_investor_profiles = %d, want 0", got)
		}
	})
}
