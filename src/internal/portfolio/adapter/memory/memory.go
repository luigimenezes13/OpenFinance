// Package memory keeps the portfolio in memory, for the tests of the use cases.
package memory

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

type Connections struct {
	mutex    sync.Mutex
	mementos []connection.Memento
}

func (r *Connections) Add(_ context.Context, c *connection.Connection) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	m := c.Memento()
	if slices.ContainsFunc(r.mementos, func(stored connection.Memento) bool { return sameItem(stored, m) }) {
		return connection.ErrAlreadyConnected
	}
	r.mementos = append(r.mementos, m)
	return nil
}

func sameItem(a, b connection.Memento) bool {
	return a.Provider == b.Provider && a.ItemReference == b.ItemReference
}

func (r *Connections) Save(_ context.Context, c *connection.Connection) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	m := c.Memento()
	index := slices.IndexFunc(r.mementos, func(stored connection.Memento) bool { return stored.ID == m.ID })
	r.mementos[index] = m
	return nil
}

func (r *Connections) ByID(_ context.Context, id connection.ID) (*connection.Connection, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	index := slices.IndexFunc(r.mementos, func(stored connection.Memento) bool { return stored.ID == id })
	if index < 0 {
		return nil, connection.ErrNotFound
	}
	return connection.FromMemento(r.mementos[index]), nil
}

func (r *Connections) ByInvestor(_ context.Context, investor shared.InvestorID) (connection.Connections, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	var found []*connection.Connection
	for _, stored := range r.mementos {
		if stored.Investor == investor {
			found = append(found, connection.FromMemento(stored))
		}
	}
	return connection.NewConnections(found...), nil
}

type Holdings struct {
	mutex    sync.Mutex
	mementos []holding.Memento
}

func (r *Holdings) ByConnection(_ context.Context, id connection.ID) (holding.Holdings, error) {
	return r.matching(func(m holding.Memento) bool { return m.Connection == id }), nil
}

func (r *Holdings) ByInvestor(_ context.Context, investor shared.InvestorID) (holding.Holdings, error) {
	return r.matching(func(m holding.Memento) bool { return m.Investor == investor }), nil
}

func (r *Holdings) matching(wanted func(holding.Memento) bool) holding.Holdings {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	var found []*holding.Holding
	for _, stored := range r.mementos {
		if wanted(stored) {
			found = append(found, holding.FromMemento(stored))
		}
	}
	return holding.NewHoldings(found...)
}

func (r *Holdings) SaveAll(_ context.Context, holdings holding.Holdings) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	holdings.Each(func(h *holding.Holding) { r.store(stored(h.Memento())) })
	return nil
}

func (r *Holdings) store(m holding.Memento) {
	index := slices.IndexFunc(r.mementos, func(candidate holding.Memento) bool { return candidate.ID == m.ID })
	if index < 0 {
		r.mementos = append(r.mementos, m)
		return
	}
	r.mementos[index] = m
}

func stored(m holding.Memento) holding.Memento {
	references := slices.Clone(m.MovementReferences)
	for _, movement := range m.PendingMovements {
		references = append(references, movement.Reference())
	}
	m.MovementReferences = references
	m.PendingMovements = nil
	return m
}

// UnitOfWork runs the change and keeps its events only when the change
// succeeds. It does not undo what the repositories in memory wrote.
type UnitOfWork struct {
	mutex     sync.Mutex
	committed []events.Event
}

func (u *UnitOfWork) Run(ctx context.Context, change func(ctx context.Context, outbox events.Outbox) error) error {
	pending := &pendingEvents{}
	if err := change(ctx, pending); err != nil {
		return err
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.committed = append(u.committed, pending.recorded...)
	return nil
}

func (u *UnitOfWork) Names() []string {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	var names []string
	for _, e := range u.committed {
		names = append(names, e.Name())
	}
	return names
}

type pendingEvents struct {
	recorded []events.Event
}

func (p *pendingEvents) Record(recorded ...events.Event) {
	p.recorded = append(p.recorded, recorded...)
}

type FeeAssessments struct {
	mutex    sync.Mutex
	mementos []fee.Memento
}

func (r *FeeAssessments) Add(_ context.Context, a *fee.Assessment) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	m := a.Memento()
	if slices.ContainsFunc(r.mementos, func(stored fee.Memento) bool { return sameSemester(stored, m) }) {
		return fee.ErrAlreadyAssessed
	}
	r.mementos = append(r.mementos, m)
	slices.SortFunc(r.mementos, func(a, b fee.Memento) int { return strings.Compare(a.Semester.Code(), b.Semester.Code()) })
	return nil
}

func sameSemester(a, b fee.Memento) bool {
	return a.Investor == b.Investor && a.Semester == b.Semester
}

func (r *FeeAssessments) ByInvestor(_ context.Context, investor shared.InvestorID) (fee.Assessments, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	var found []*fee.Assessment
	for _, stored := range r.mementos {
		if stored.Investor != investor {
			continue
		}
		assessment, err := fee.FromMemento(stored)
		if err != nil {
			return fee.Assessments{}, err
		}
		found = append(found, assessment)
	}
	return fee.NewAssessments(found...), nil
}

func (r *FeeAssessments) Latest(ctx context.Context, investor shared.InvestorID) (*fee.Assessment, error) {
	assessments, err := r.ByInvestor(ctx, investor)
	if err != nil {
		return nil, err
	}
	var latest *fee.Assessment
	assessments.Each(func(a *fee.Assessment) { latest = a })
	if latest == nil {
		return nil, fee.ErrNoAssessment
	}
	return latest, nil
}

type InvestorProfiles struct {
	mutex    sync.Mutex
	mementos map[shared.InvestorID]profile.Memento
}

func (r *InvestorProfiles) Save(_ context.Context, p *profile.InvestorProfile) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.mementos == nil {
		r.mementos = map[shared.InvestorID]profile.Memento{}
	}
	m := p.Memento()
	r.mementos[m.Investor] = m
	return nil
}

func (r *InvestorProfiles) ByInvestor(_ context.Context, investor shared.InvestorID) (*profile.InvestorProfile, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	stored, found := r.mementos[investor]
	if !found {
		return nil, profile.ErrNotAssessed
	}
	return profile.FromMemento(stored), nil
}
