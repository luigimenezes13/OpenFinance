// Package listconnections is the use case of listing the connections of an
// investor.
package listconnections

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Lister struct {
	connections connection.Repository
}

func New(connections connection.Repository) *Lister {
	return &Lister{connections: connections}
}

func (l *Lister) List(ctx context.Context, investor shared.InvestorID) ([]view.Connection, error) {
	connections, err := l.connections.ByInvestor(ctx, investor)
	if err != nil {
		return nil, err
	}
	listed := []view.Connection{}
	connections.Each(func(c *connection.Connection) { listed = append(listed, view.FromConnection(c)) })
	return listed, nil
}
