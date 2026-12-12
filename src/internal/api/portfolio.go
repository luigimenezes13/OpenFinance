package api

import (
	"maps"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessperformancefee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/connectinstitution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/consolidateportfolio"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listconnections"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/listfeeassessments"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureperformance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/synchronizeconnection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Portfolio has the use cases of the portfolio.
type Portfolio struct {
	Connector    *connectinstitution.Connector
	Lister       *listconnections.Lister
	Synchronizer *synchronizeconnection.Synchronizer
	Consolidator *consolidateportfolio.Consolidator
	Measurer     *measureperformance.Measurer
	FeeAssessor  *assessperformancefee.Assessor
	FeeLister    *listfeeassessments.Lister
	Allocation   AllocationFeature
}

type investorHandler func(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error

func (s *Server) portfolioRoutes(mux *http.ServeMux) {
	routes := map[string]investorHandler{
		"POST /v1/portfolio/connections":                       s.connectInstitution,
		"GET /v1/portfolio/connections":                        s.listPortfolioConnections,
		"POST /v1/portfolio/connections/{id}/synchronizations": s.synchronizeConnection,
		"GET /v1/portfolio/holdings":                           s.consolidatedPortfolio,
		"GET /v1/portfolio/performance":                        s.portfolioPerformance,
		"POST /v1/portfolio/fee-assessments":                   s.assessPerformanceFee,
		"GET /v1/portfolio/fee-assessments":                    s.listFeeAssessments,
	}
	maps.Copy(routes, s.portfolio.allocation().handlers())
	for pattern, h := range routes {
		mux.HandleFunc(pattern, s.auth(s.asInvestor(h)))
	}
}

func (s *Server) asInvestor(h investorHandler) func(http.ResponseWriter, *http.Request, uuid.UUID) error {
	return func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		investor, err := shared.NewInvestorID(userID)
		if err != nil {
			return err
		}
		return h(w, r, investor)
	}
}

type portfolioConnection struct {
	ID                 uuid.UUID  `json:"id"`
	Provider           string     `json:"provider"`
	ItemID             string     `json:"item_id"`
	InstitutionName    string     `json:"institution_name"`
	ConnectedAt        time.Time  `json:"connected_at"`
	LastSynchronizedAt *time.Time `json:"last_synchronized_at"`
}

func newPortfolioConnection(c view.Connection) portfolioConnection {
	return portfolioConnection{c.ID, c.Provider, c.ItemReference, c.InstitutionName, c.ConnectedAt, orNull(c.LastSynchronizedAt)}
}

func (s *Server) connectInstitution(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	var in struct {
		ItemID string `json:"item_id"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.ItemID == "" {
		return badRequest("item_id é obrigatório")
	}
	c, err := s.portfolio.Connector.Connect(r.Context(), investor, in.ItemID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, newPortfolioConnection(c))
}

func (s *Server) listPortfolioConnections(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	listed, err := s.portfolio.Lister.List(r.Context(), investor)
	if err != nil {
		return err
	}
	out := make([]portfolioConnection, len(listed))
	for i, c := range listed {
		out[i] = newPortfolioConnection(c)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"connections": out})
}

func (s *Server) synchronizeConnection(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	id, err := parseID(r.PathValue("id"), "id da conexão")
	if err != nil {
		return err
	}
	connectionID, err := connection.NewID(id)
	if err != nil {
		return badRequest("id da conexão não é um uuid válido")
	}
	result, err := s.portfolio.Synchronizer.Synchronize(r.Context(), investor, connectionID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		Connection portfolioConnection `json:"connection"`
		Holdings   int                 `json:"holdings"`
	}{newPortfolioConnection(result.Connection), result.Holdings})
}
