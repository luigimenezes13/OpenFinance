// Package assessinvestorprofile is the use case of assessing the profile of
// an investor from the answers to the questionnaire. Answering again replaces
// the profile.
package assessinvestorprofile

import (
	"context"
	"errors"
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/application/view"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

// Answers are the codes of the answers, as the investor gave them.
type Answers struct {
	Objective        string
	EmergencyReserve string
	Horizon          string
	Knowledge        string
}

func (a Answers) parsed() (profile.Answers, error) {
	objective, objectiveRefused := profile.ParseObjective(a.Objective)
	reserve, reserveRefused := profile.ParseEmergencyReserve(a.EmergencyReserve)
	horizon, horizonRefused := profile.ParseHorizon(a.Horizon)
	knowledge, knowledgeRefused := profile.ParseKnowledge(a.Knowledge)
	answers := profile.NewAnswers(objective, profile.NewFinancialSituation(reserve, horizon), knowledge)
	return answers, errors.Join(objectiveRefused, reserveRefused, horizonRefused, knowledgeRefused)
}

type Assessor struct {
	profiles   profile.Repository
	dispatcher events.Dispatcher
	now        func() time.Time
}

func New(profiles profile.Repository, dispatcher events.Dispatcher, now func() time.Time) *Assessor {
	return &Assessor{profiles: profiles, dispatcher: dispatcher, now: now}
}

func (a *Assessor) Assess(ctx context.Context, investor shared.InvestorID, given Answers) (view.InvestorProfile, error) {
	answers, err := given.parsed()
	if err != nil {
		return view.InvestorProfile{}, err
	}
	assessed, err := profile.Assess(investor, answers, a.now())
	if err != nil {
		return view.InvestorProfile{}, err
	}
	if err := a.profiles.Save(ctx, assessed); err != nil {
		return view.InvestorProfile{}, err
	}
	a.dispatcher.Dispatch(ctx, assessed.RecordedEvents())
	return view.FromInvestorProfile(assessed), nil
}
