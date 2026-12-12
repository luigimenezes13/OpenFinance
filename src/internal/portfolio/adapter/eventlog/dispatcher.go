// Package eventlog publishes the domain events of the portfolio to the
// structured log, with one mapper for each event.
package eventlog

import (
	"context"
	"log/slog"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

// Mapper turns one kind of event into log attributes.
type Mapper interface {
	Attributes(event events.Event) []slog.Attr
}

type Dispatcher struct {
	log     *slog.Logger
	mappers map[string]Mapper
}

func New(log *slog.Logger) *Dispatcher {
	return &Dispatcher{log: log, mappers: map[string]Mapper{
		"InstitutionConnected":    InstitutionConnectedMapper{},
		"PositionRecorded":        PositionRecordedMapper{},
		"MovementRegistered":      MovementRegisteredMapper{},
		"PerformanceFeeAssessed":  PerformanceFeeAssessedMapper{},
		"InvestorProfileAssessed": InvestorProfileAssessedMapper{},
	}}
}

func (d *Dispatcher) Dispatch(ctx context.Context, recorded []events.Event) {
	for _, event := range recorded {
		d.log.LogAttrs(ctx, slog.LevelInfo, "domain event", d.attributes(event)...)
	}
}

func (d *Dispatcher) attributes(event events.Event) []slog.Attr {
	attributes := []slog.Attr{slog.String("event", event.Name()), slog.Time("occurred_at", event.OccurredAt())}
	mapper, known := d.mappers[event.Name()]
	if !known {
		return attributes
	}
	return append(attributes, mapper.Attributes(event)...)
}
