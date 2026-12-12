// Package synchronizeconnection is the use case of reading the holdings of a
// connection from its institution.
package synchronizeconnection

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type Dependencies struct {
	Connections connection.Repository
	Holdings    holding.Repository
	Provider    institution.Provider
	UnitOfWork  events.UnitOfWork
	Now         func() time.Time
	NewID       func() uuid.UUID
}

type Synchronizer struct {
	dependencies Dependencies
}

func New(dependencies Dependencies) *Synchronizer {
	return &Synchronizer{dependencies: dependencies}
}

// Result is the connection after the synchronization, and how many holdings
// the institution reported.
type Result struct {
	Connection view.Connection
	Holdings   int
}

func (s *Synchronizer) Synchronize(ctx context.Context, investor shared.InvestorID, id connection.ID) (Result, error) {
	synchronized, err := s.ownedConnection(ctx, investor, id)
	if err != nil {
		return Result{}, err
	}
	statements, err := s.statements(ctx, synchronized)
	if err != nil {
		return Result{}, err
	}
	err = s.dependencies.UnitOfWork.Run(ctx, func(ctx context.Context, outbox events.Outbox) error {
		return s.save(ctx, outbox, investor, synchronized, statements)
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Connection: view.FromConnection(synchronized), Holdings: len(statements)}, nil
}

// save applies what the institution reported to the holdings it reads in the
// transaction, after the provider was asked, so no call to it holds the
// transaction open.
func (s *Synchronizer) save(ctx context.Context, outbox events.Outbox, investor shared.InvestorID, synchronized *connection.Connection, statements []institution.Statement) error {
	holdings, err := s.applied(ctx, investor, synchronized.ID(), statements)
	if err != nil {
		return err
	}
	if err := s.dependencies.Holdings.SaveAll(ctx, holdings); err != nil {
		return err
	}
	synchronized.MarkSynchronized(s.dependencies.Now())
	if err := s.dependencies.Connections.Save(ctx, synchronized); err != nil {
		return err
	}
	outbox.Record(holdings.RecordedEvents()...)
	outbox.Record(synchronized.RecordedEvents()...)
	return nil
}

func (s *Synchronizer) ownedConnection(ctx context.Context, investor shared.InvestorID, id connection.ID) (*connection.Connection, error) {
	found, err := s.dependencies.Connections.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found.BelongsTo(investor) {
		return nil, shared.ErrForbidden
	}
	if !found.IsServedBy(s.dependencies.Provider.Name()) {
		return nil, connection.ErrProviderMismatch
	}
	return found, nil
}

func (s *Synchronizer) statements(ctx context.Context, synchronized *connection.Connection) ([]institution.Statement, error) {
	reported, err := s.dependencies.Provider.Holdings(ctx, synchronized.ItemReference())
	if err != nil {
		return nil, err
	}
	statements := make([]institution.Statement, 0, len(reported))
	for _, reportedHolding := range reported {
		movements, err := s.dependencies.Provider.Movements(ctx, reportedHolding.Reference, synchronized.MovementsSince())
		if err != nil {
			return nil, err
		}
		statements = append(statements, institution.Statement{Holding: reportedHolding, Movements: movements})
	}
	return statements, nil
}

func (s *Synchronizer) applied(ctx context.Context, investor shared.InvestorID, connectionID connection.ID, statements []institution.Statement) (holding.Holdings, error) {
	holdings, err := s.dependencies.Holdings.ByConnection(ctx, connectionID)
	if err != nil {
		return holding.Holdings{}, err
	}
	for _, statement := range statements {
		if err := s.apply(&holdings, investor, connectionID, statement); err != nil {
			return holding.Holdings{}, err
		}
	}
	return holdings, nil
}

func (s *Synchronizer) apply(holdings *holding.Holdings, investor shared.InvestorID, connectionID connection.ID, statement institution.Statement) error {
	tracked, err := holdings.Track(statement.Holding.Reference, func() (*holding.Holding, error) {
		id, err := holding.NewID(s.dependencies.NewID())
		if err != nil {
			return nil, err
		}
		return statement.Open(id, investor, connectionID)
	})
	if err != nil {
		return err
	}
	return statement.ApplyTo(tracked)
}
