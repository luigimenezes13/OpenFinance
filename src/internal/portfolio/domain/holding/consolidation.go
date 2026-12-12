package holding

import (
	"cmp"
	"slices"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

// Consolidation is the portfolio totaled three ways.
type Consolidation struct {
	byInstitution Subtotals
	byKind        Subtotals
	byCurrency    Subtotals
}

func (c *Consolidation) include(h *Holding, directory InstitutionDirectory) {
	if h.latest == nil {
		return
	}
	net := h.latest.net
	c.byInstitution.add(directory.InstitutionOf(h.connection), net)
	c.byKind.add(h.kind.code, net)
	c.byCurrency.add(h.currency.Code(), net)
}

func (c *Consolidation) sort() {
	c.byInstitution.sort()
	c.byKind.sort()
	c.byCurrency.sort()
}

func (c Consolidation) ByInstitution() Subtotals { return c.byInstitution }

func (c Consolidation) ByKind() Subtotals { return c.byKind }

func (c Consolidation) ByCurrency() Subtotals { return c.byCurrency }

// Subtotal is the net value of the holdings that share a label, in one currency.
type Subtotal struct {
	label string
	net   shared.Money
}

func (s Subtotal) Label() string { return s.label }

func (s Subtotal) Net() shared.Money { return s.net }

func (s Subtotal) groups(label string, amount shared.Money) bool {
	return s.label == label && s.net.IsIn(amount.Currency())
}

// Subtotals are ordered by label and then by currency.
type Subtotals struct {
	items []Subtotal
}

func (s Subtotals) Each(visit func(Subtotal)) {
	for _, item := range s.items {
		visit(item)
	}
}

func (s *Subtotals) add(label string, amount shared.Money) {
	index := slices.IndexFunc(s.items, func(item Subtotal) bool { return item.groups(label, amount) })
	if index < 0 {
		s.items = append(s.items, Subtotal{label: label, net: amount})
		return
	}
	sum, _ := s.items[index].net.Add(amount)
	s.items[index].net = sum
}

func (s *Subtotals) sort() {
	slices.SortFunc(s.items, func(a, b Subtotal) int {
		return cmp.Or(cmp.Compare(a.label, b.label), cmp.Compare(a.net.Currency().Code(), b.net.Currency().Code()))
	})
}
