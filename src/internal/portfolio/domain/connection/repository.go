package connection

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Repository interface {
	// Add stores a new connection. An item that already has a connection, of
	// any investor, is ErrAlreadyConnected.
	Add(ctx context.Context, connection *Connection) error
	Save(ctx context.Context, connection *Connection) error
	// ByID returns ErrNotFound when no investor has the connection.
	ByID(ctx context.Context, id ID) (*Connection, error)
	ByInvestor(ctx context.Context, investor shared.InvestorID) (Connections, error)
}

// Connections is the connections of an investor, oldest first.
type Connections struct {
	items []*Connection
}

func NewConnections(items ...*Connection) Connections {
	return Connections{items: items}
}

func (c Connections) Each(visit func(*Connection)) {
	for _, item := range c.items {
		visit(item)
	}
}

// InstitutionOf names the institution of the connection, or nothing when the
// connection is not one of these.
func (c Connections) InstitutionOf(id ID) string {
	for _, item := range c.items {
		if item.id == id {
			return item.institutionName
		}
	}
	return ""
}
