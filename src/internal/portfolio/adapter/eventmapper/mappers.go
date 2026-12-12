// Package eventmapper turns each event of the portfolio into the payload of
// its envelope, with one mapper and one version for each event. A payload is
// the contract with the subscribers, who never import the types of the
// portfolio. It carries identities, dates and codes, and leaves out amounts
// and the answers of the investor: the log subscriber writes it as it is.
// Changing the shape of a payload is a new version.
package eventmapper

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
)

// All are the mappers of every event the portfolio records.
func All() []outbox.Mapper {
	return []outbox.Mapper{InstitutionConnected(), PositionRecorded(), MovementRegistered(), PerformanceFeeAssessed(), InvestorProfileAssessed()}
}

type institutionConnectedV1 struct {
	ConnectionID    string `json:"connection_id"`
	InvestorID      string `json:"investor_id"`
	Provider        string `json:"provider"`
	InstitutionName string `json:"institution_name"`
}

func InstitutionConnected() outbox.Mapper {
	return outbox.MapperFor(connection.InstitutionConnected{}.Name(), 1, func(connected connection.InstitutionConnected) institutionConnectedV1 {
		return institutionConnectedV1{
			ConnectionID:    connected.Connection().String(),
			InvestorID:      connected.Investor().String(),
			Provider:        connected.Provider(),
			InstitutionName: connected.InstitutionName(),
		}
	})
}

type positionRecordedV1 struct {
	HoldingID  string `json:"holding_id"`
	InvestorID string `json:"investor_id"`
	AsOf       string `json:"as_of"`
}

func PositionRecorded() outbox.Mapper {
	return outbox.MapperFor(holding.PositionRecorded{}.Name(), 1, func(recorded holding.PositionRecorded) positionRecordedV1 {
		snapshot := recorded.Snapshot()
		return positionRecordedV1{
			HoldingID:  recorded.Holding().String(),
			InvestorID: recorded.Investor().String(),
			AsOf:       snapshot.AsOf().String(),
		}
	})
}

type movementRegisteredV1 struct {
	HoldingID  string `json:"holding_id"`
	InvestorID string `json:"investor_id"`
	Reference  string `json:"reference"`
	Kind       string `json:"kind"`
}

func MovementRegistered() outbox.Mapper {
	return outbox.MapperFor(holding.MovementRegistered{}.Name(), 1, func(registered holding.MovementRegistered) movementRegisteredV1 {
		movement := registered.Movement()
		return movementRegisteredV1{
			HoldingID:  registered.Holding().String(),
			InvestorID: registered.Investor().String(),
			Reference:  movement.Reference(),
			Kind:       movement.Kind().Code(),
		}
	})
}

type performanceFeeAssessedV1 struct {
	AssessmentID string `json:"assessment_id"`
	InvestorID   string `json:"investor_id"`
	Semester     string `json:"semester"`
	Charging     string `json:"charging"`
}

func PerformanceFeeAssessed() outbox.Mapper {
	return outbox.MapperFor(fee.PerformanceFeeAssessed{}.Name(), 1, func(assessed fee.PerformanceFeeAssessed) performanceFeeAssessedV1 {
		return performanceFeeAssessedV1{
			AssessmentID: assessed.Assessment().String(),
			InvestorID:   assessed.Investor().String(),
			Semester:     assessed.Semester().Code(),
			Charging:     assessed.Charging(),
		}
	})
}

type investorProfileAssessedV1 struct {
	InvestorID  string `json:"investor_id"`
	RiskProfile string `json:"risk_profile"`
	ValidUntil  string `json:"valid_until"`
}

func InvestorProfileAssessed() outbox.Mapper {
	return outbox.MapperFor(profile.InvestorProfileAssessed{}.Name(), 1, func(assessed profile.InvestorProfileAssessed) investorProfileAssessedV1 {
		return investorProfileAssessedV1{
			InvestorID:  assessed.Investor().String(),
			RiskProfile: assessed.RiskProfile().Code(),
			ValidUntil:  assessed.ValidUntil().String(),
		}
	})
}
