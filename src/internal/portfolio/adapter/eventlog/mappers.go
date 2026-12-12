package eventlog

import (
	"log/slog"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type InstitutionConnectedMapper struct{}

func (InstitutionConnectedMapper) Attributes(event events.Event) []slog.Attr {
	connected, ok := event.(connection.InstitutionConnected)
	if !ok {
		return nil
	}
	return []slog.Attr{
		slog.String("connection_id", connected.Connection().String()),
		slog.String("investor_id", connected.Investor().String()),
		slog.String("provider", connected.Provider()),
		slog.String("institution_name", connected.InstitutionName()),
	}
}

// PositionRecordedMapper leaves the value of the position out of the log.
type PositionRecordedMapper struct{}

func (PositionRecordedMapper) Attributes(event events.Event) []slog.Attr {
	recorded, ok := event.(holding.PositionRecorded)
	if !ok {
		return nil
	}
	snapshot := recorded.Snapshot()
	return []slog.Attr{
		slog.String("holding_id", recorded.Holding().String()),
		slog.String("investor_id", recorded.Investor().String()),
		slog.String("as_of", snapshot.AsOf().String()),
	}
}

// MovementRegisteredMapper leaves the amount of the movement out of the log.
type MovementRegisteredMapper struct{}

func (MovementRegisteredMapper) Attributes(event events.Event) []slog.Attr {
	registered, ok := event.(holding.MovementRegistered)
	if !ok {
		return nil
	}
	movement := registered.Movement()
	return []slog.Attr{
		slog.String("holding_id", registered.Holding().String()),
		slog.String("investor_id", registered.Investor().String()),
		slog.String("reference", movement.Reference()),
		slog.String("kind", movement.Kind().Code()),
	}
}

// PerformanceFeeAssessedMapper leaves the amounts of the assessment out of the
// log, and says that charging is disabled.
type PerformanceFeeAssessedMapper struct{}

func (PerformanceFeeAssessedMapper) Attributes(event events.Event) []slog.Attr {
	assessed, ok := event.(fee.PerformanceFeeAssessed)
	if !ok {
		return nil
	}
	return []slog.Attr{
		slog.String("assessment_id", assessed.Assessment().String()),
		slog.String("investor_id", assessed.Investor().String()),
		slog.String("semester", assessed.Semester().Code()),
		slog.String("charging", assessed.Charging()),
	}
}

// InvestorProfileAssessedMapper leaves the answers of the investor out of the
// log.
type InvestorProfileAssessedMapper struct{}

func (InvestorProfileAssessedMapper) Attributes(event events.Event) []slog.Attr {
	assessed, ok := event.(profile.InvestorProfileAssessed)
	if !ok {
		return nil
	}
	return []slog.Attr{
		slog.String("investor_id", assessed.Investor().String()),
		slog.String("risk_profile", assessed.RiskProfile().Code()),
		slog.String("valid_until", assessed.ValidUntil().String()),
	}
}
