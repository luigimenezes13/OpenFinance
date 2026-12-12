package holding

import (
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

// Holdings is a set of holdings, in the order they were given.
type Holdings struct {
	items []*Holding
}

func NewHoldings(items ...*Holding) Holdings {
	return Holdings{items: items}
}

// Track returns the holding with the reference, and opens and keeps one with
// open when there is none.
func (h *Holdings) Track(reference string, open func() (*Holding, error)) (*Holding, error) {
	for _, item := range h.items {
		if item.reference == reference {
			return item, nil
		}
	}
	opened, err := open()
	if err != nil {
		return nil, err
	}
	h.items = append(h.items, opened)
	return opened, nil
}

func (h Holdings) Active() Holdings {
	var active []*Holding
	for _, item := range h.items {
		if !item.IsWithdrawn() {
			active = append(active, item)
		}
	}
	return Holdings{items: active}
}

func (h Holdings) Each(visit func(*Holding)) {
	for _, item := range h.items {
		visit(item)
	}
}

func (h Holdings) Count() int { return len(h.items) }

func (h Holdings) RecordedEvents() []events.Event {
	var recorded []events.Event
	for _, item := range h.items {
		recorded = append(recorded, item.RecordedEvents()...)
	}
	return recorded
}

// InstitutionDirectory names the institution of a connection.
type InstitutionDirectory interface {
	InstitutionOf(connection.ID) string
}

// Consolidate totals the net value of the latest snapshot of each holding by
// institution, by kind and by currency. Amounts in different currencies are
// never added: each total is of one currency. A holding without snapshot is
// left out.
func (h Holdings) Consolidate(directory InstitutionDirectory) Consolidation {
	var c Consolidation
	for _, item := range h.items {
		c.include(item, directory)
	}
	c.sort()
	return c
}
