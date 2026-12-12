package connection

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type InstitutionConnected struct {
	connection      ID
	investor        shared.InvestorID
	provider        string
	institutionName string
	occurredAt      time.Time
}

func (e InstitutionConnected) Name() string { return "InstitutionConnected" }

func (e InstitutionConnected) OccurredAt() time.Time { return e.occurredAt }

func (e InstitutionConnected) Connection() ID { return e.connection }

func (e InstitutionConnected) Investor() shared.InvestorID { return e.investor }

func (e InstitutionConnected) Provider() string { return e.provider }

func (e InstitutionConnected) InstitutionName() string { return e.institutionName }
