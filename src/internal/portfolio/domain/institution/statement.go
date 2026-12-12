package institution

import (
	"errors"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

var ErrReportedStatus = errors.New("situação informada pela instituição inválida")

// ReportedStatus tells whether the investor still holds the investment.
type ReportedStatus struct {
	code string
}

var (
	StillHeld       = ReportedStatus{"active"}
	WithdrawnInFull = ReportedStatus{"withdrawn"}
)

type effect func(reported ReportedHolding, target *holding.Holding) error

var effects = map[ReportedStatus]effect{
	StillHeld:       recordPosition,
	WithdrawnInFull: withdraw,
}

func recordPosition(reported ReportedHolding, target *holding.Holding) error {
	snapshot, err := holding.NewPositionSnapshot(shared.DateOf(reported.AsOf), reported.Gross, reported.Net, reported.Taxes)
	if err != nil {
		return err
	}
	return target.Record(snapshot)
}

func withdraw(reported ReportedHolding, target *holding.Holding) error {
	target.Withdraw(shared.DateOf(reported.AsOf))
	return nil
}

// Statement is what the institution reported about one holding in one
// synchronization.
type Statement struct {
	Holding   ReportedHolding
	Movements []ReportedMovement
}

func (s Statement) Open(id holding.ID, investor shared.InvestorID, connectionID connection.ID) (*holding.Holding, error) {
	return holding.Open(id, investor, connectionID, s.Holding.Reference, s.Holding.Name, s.Holding.Kind, s.Holding.Currency)
}

// ApplyTo brings target up to the statement: the position or the withdrawal
// first, then the movements, which a withdrawn holding still registers.
func (s Statement) ApplyTo(target *holding.Holding) error {
	apply, known := effects[s.Holding.Status]
	if !known {
		return ErrReportedStatus
	}
	if err := apply(s.Holding, target); err != nil {
		return err
	}
	return s.register(target)
}

func (s Statement) register(target *holding.Holding) error {
	for _, reported := range s.Movements {
		if err := registerMovement(reported, target); err != nil {
			return err
		}
	}
	return nil
}

func registerMovement(reported ReportedMovement, target *holding.Holding) error {
	movement, err := holding.NewMovement(reported.Reference, reported.Kind, reported.Amount, reported.OccurredAt)
	if err != nil {
		return err
	}
	return target.Register(movement)
}
