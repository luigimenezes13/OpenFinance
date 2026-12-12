package fee

import (
	"time"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type PerformanceFeeAssessed struct {
	assessment ID
	investor   shared.InvestorID
	semester   Semester
	calculated shared.Money
	due        shared.Money
	charging   string
	occurredAt time.Time
}

func (e PerformanceFeeAssessed) Name() string { return "PerformanceFeeAssessed" }

func (e PerformanceFeeAssessed) OccurredAt() time.Time { return e.occurredAt }

func (e PerformanceFeeAssessed) Assessment() ID { return e.assessment }

func (e PerformanceFeeAssessed) Investor() shared.InvestorID { return e.investor }

func (e PerformanceFeeAssessed) Semester() Semester { return e.semester }

func (e PerformanceFeeAssessed) Calculated() shared.Money { return e.calculated }

func (e PerformanceFeeAssessed) Due() shared.Money { return e.due }

func (e PerformanceFeeAssessed) Charging() string { return e.charging }
