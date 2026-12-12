// Package readinvestorprofile is the use case of reading the profile of an
// investor.
package readinvestorprofile

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Reader struct {
	profiles profile.Repository
}

func New(profiles profile.Repository) *Reader {
	return &Reader{profiles: profiles}
}

func (r *Reader) Read(ctx context.Context, investor shared.InvestorID) (view.InvestorProfile, error) {
	found, err := r.profiles.ByInvestor(ctx, investor)
	if err != nil {
		return view.InvestorProfile{}, err
	}
	return view.FromInvestorProfile(found), nil
}
