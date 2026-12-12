// Package connectinstitution is the use case of connecting an institution to
// the portfolio of an investor.
package connectinstitution

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type Connector struct {
	connections connection.Repository
	provider    institution.Provider
	unitOfWork  events.UnitOfWork
	now         func() time.Time
	newID       func() uuid.UUID
}

func New(connections connection.Repository, provider institution.Provider, unitOfWork events.UnitOfWork, now func() time.Time, newID func() uuid.UUID) *Connector {
	return &Connector{connections: connections, provider: provider, unitOfWork: unitOfWork, now: now, newID: newID}
}

func (c *Connector) Connect(ctx context.Context, investor shared.InvestorID, itemReference string) (view.Connection, error) {
	reported, err := c.provider.Institution(ctx, itemReference)
	if err != nil {
		return view.Connection{}, err
	}
	id, err := connection.NewID(c.newID())
	if err != nil {
		return view.Connection{}, err
	}
	opened, err := connection.Open(id, investor, c.provider.Name(), itemReference, reported.Name, c.now())
	if err != nil {
		return view.Connection{}, err
	}
	err = c.unitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		return c.add(ctx, outbox, opened)
	})
	if err != nil {
		return view.Connection{}, err
	}
	return view.FromConnection(opened), nil
}

func (c *Connector) add(ctx context.Context, outbox events.Outbox, opened *connection.Connection) error {
	if err := c.connections.Add(ctx, opened); err != nil {
		return err
	}
	outbox.Record(opened.RecordedEvents()...)
	return nil
}
