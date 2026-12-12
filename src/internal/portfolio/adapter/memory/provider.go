package memory

import (
	"context"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
)

// Provider answers with its fields, and keeps the since of each Movements call.
type Provider struct {
	Named            string
	InstitutionName  string
	Reported         []institution.ReportedHolding
	ReportedMovement map[string][]institution.ReportedMovement
	Failure          error
	Since            []time.Time
}

func (p *Provider) Name() string { return p.Named }

func (p *Provider) Institution(context.Context, string) (institution.ReportedInstitution, error) {
	return institution.ReportedInstitution{Name: p.InstitutionName}, p.Failure
}

func (p *Provider) Holdings(context.Context, string) ([]institution.ReportedHolding, error) {
	return p.Reported, p.Failure
}

func (p *Provider) Movements(_ context.Context, holdingReference string, since time.Time) ([]institution.ReportedMovement, error) {
	p.Since = append(p.Since, since)
	return p.ReportedMovement[holdingReference], p.Failure
}
