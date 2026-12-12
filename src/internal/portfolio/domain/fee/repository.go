package fee

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Repository interface {
	// Add stores a new assessment. A semester that the investor already has
	// an assessment of is ErrAlreadyAssessed.
	Add(ctx context.Context, assessment *Assessment) error
	// ByInvestor returns the assessments of the investor in semester order.
	ByInvestor(ctx context.Context, investor shared.InvestorID) (Assessments, error)
	// Latest returns the assessment of the last semester of the investor, or
	// ErrNoAssessment.
	Latest(ctx context.Context, investor shared.InvestorID) (*Assessment, error)
}

// Assessments are the assessments of an investor, in semester order.
type Assessments struct {
	items []*Assessment
}

func NewAssessments(items ...*Assessment) Assessments {
	return Assessments{items: items}
}

func (a Assessments) Each(visit func(*Assessment)) {
	for _, item := range a.items {
		visit(item)
	}
}

func (a Assessments) Count() int { return len(a.items) }
