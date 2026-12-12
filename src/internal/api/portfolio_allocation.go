package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/assessinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/measureallocationdrift"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/readinvestorprofile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

const allocationNotice = "Comparação, por classe de ativo, entre a sua carteira e a alocação de referência do seu perfil de investidor. " +
	"Não é recomendação de compra ou venda de nenhum ativo e não é promessa de retorno."

const (
	putInvestorProfile      = "PUT /v1/portfolio/investor-profile"
	getInvestorProfile      = "GET /v1/portfolio/investor-profile"
	getAllocationSuggestion = "GET /v1/portfolio/allocation-suggestion"
)

var errFeatureDisabled = errors.New("este recurso está desligado")

// AllocationFeature is the investor profile and the allocation drift, served
// or not. Either way the routes exist, so the answer of a disabled feature is
// a clear error rather than a route that is missing.
type AllocationFeature interface {
	handlers() map[string]investorHandler
}

// AllocationOff answers every route of the feature with feature_disabled. It
// holds no use case, so none of them can be reached.
type AllocationOff struct{}

func (AllocationOff) handlers() map[string]investorHandler {
	return map[string]investorHandler{
		putInvestorProfile:      featureDisabled,
		getInvestorProfile:      featureDisabled,
		getAllocationSuggestion: featureDisabled,
	}
}

func featureDisabled(http.ResponseWriter, *http.Request, shared.InvestorID) error {
	return errFeatureDisabled
}

type AllocationOn struct {
	Assessor *assessinvestorprofile.Assessor
	Reader   *readinvestorprofile.Reader
	Measurer *measureallocationdrift.Measurer
}

func (a AllocationOn) handlers() map[string]investorHandler {
	return map[string]investorHandler{
		putInvestorProfile:      a.assessInvestorProfile,
		getInvestorProfile:      a.readInvestorProfile,
		getAllocationSuggestion: a.measureAllocationDrift,
	}
}

func (p *Portfolio) allocation() AllocationFeature {
	if p == nil || p.Allocation == nil {
		return AllocationOff{}
	}
	return p.Allocation
}

type investorProfile struct {
	Objective        string    `json:"objective"`
	EmergencyReserve string    `json:"emergency_reserve"`
	Horizon          string    `json:"horizon"`
	Knowledge        string    `json:"knowledge"`
	RiskProfile      string    `json:"risk_profile"`
	AssessedAt       time.Time `json:"assessed_at"`
	ValidUntil       string    `json:"valid_until"`
}

func newInvestorProfile(p view.InvestorProfile) investorProfile {
	return investorProfile{p.Objective, p.EmergencyReserve, p.Horizon, p.Knowledge, p.RiskProfile, p.AssessedAt.UTC(), dateOnly(p.ValidUntil)}
}

type classDrift struct {
	Class           string `json:"class"`
	Value           int64  `json:"value"`
	CurrentShare    string `json:"current_share"`
	TargetShare     string `json:"target_share"`
	ShareDifference string `json:"share_difference"`
	ValueDifference int64  `json:"value_difference"`
}

type allocationDrift struct {
	RiskProfile       string       `json:"risk_profile"`
	Currency          string       `json:"currency"`
	Total             int64        `json:"total"`
	Classes           []classDrift `json:"classes"`
	LeftOutCurrencies []string     `json:"left_out_currencies"`
	Notice            string       `json:"notice"`
}

func newAllocationDrift(d view.AllocationDrift) allocationDrift {
	classes := converted(d.Classes, func(c view.ClassDrift) classDrift {
		return classDrift{c.Class, c.Value, c.CurrentShare, c.TargetShare, c.ShareDifference, c.ValueDifference}
	})
	return allocationDrift{d.RiskProfile, d.Currency, d.Total, classes, d.LeftOutCurrencies, allocationNotice}
}

func (a AllocationOn) assessInvestorProfile(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	var in struct {
		Objective        string `json:"objective"`
		EmergencyReserve string `json:"emergency_reserve"`
		Horizon          string `json:"horizon"`
		Knowledge        string `json:"knowledge"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	assessed, err := a.Assessor.Assess(r.Context(), investor, assessinvestorprofile.Answers(in))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newInvestorProfile(assessed))
}

func (a AllocationOn) readInvestorProfile(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	found, err := a.Reader.Read(r.Context(), investor)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newInvestorProfile(found))
}

func (a AllocationOn) measureAllocationDrift(w http.ResponseWriter, r *http.Request, investor shared.InvestorID) error {
	drift, err := a.Measurer.Measure(r.Context(), investor)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newAllocationDrift(drift))
}
