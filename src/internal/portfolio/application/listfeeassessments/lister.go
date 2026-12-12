// Package listfeeassessments is the use case of listing the performance fee
// assessments of an investor.
package listfeeassessments

import (
	"context"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type Lister struct {
	assessments fee.Repository
	policy      fee.ChargingPolicy
}

func New(assessments fee.Repository, policy fee.ChargingPolicy) *Lister {
	return &Lister{assessments: assessments, policy: policy}
}

func (l *Lister) List(ctx context.Context, investor shared.InvestorID) (view.FeeAssessments, error) {
	assessments, err := l.assessments.ByInvestor(ctx, investor)
	if err != nil {
		return view.FeeAssessments{}, err
	}
	return view.FromAssessments(assessments, l.policy), nil
}
