package profile

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Repository interface {
	// Save stores the profile, replacing the one the investor had.
	Save(ctx context.Context, profile *InvestorProfile) error
	// ByInvestor returns the profile of the investor, or ErrNotAssessed.
	ByInvestor(ctx context.Context, investor shared.InvestorID) (*InvestorProfile, error)
}
