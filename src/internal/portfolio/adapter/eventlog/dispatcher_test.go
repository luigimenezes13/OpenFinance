package eventlog_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventlog"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared/events"
)

var (
	investorUUID   = uuid.MustParse("0b8a8f0e-2f4f-4c55-9a43-0e1d4c3b7a01")
	connectionUUID = uuid.MustParse("5c1f8d3a-7e2b-4d6c-8a9f-1b2c3d4e5f60")
	holdingUUID    = uuid.MustParse("9a0e5b1c-3d2f-4e6a-8b7c-0d1e2f3a4b50")
	assessmentUUID = uuid.MustParse("3e7d1c2b-5a4f-4b6e-9c8d-7f6e5d4c3b20")
	at             = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
)

func mustID[T any](id T, err error) T {
	if err != nil {
		panic(err)
	}
	return id
}

type unknown struct{}

func (unknown) Name() string          { return "SomethingHappened" }
func (unknown) OccurredAt() time.Time { return at }

func recordedEvents(t *testing.T) []events.Event {
	t.Helper()
	investor := mustID(shared.NewInvestorID(investorUUID))
	connectionID := mustID(connection.NewID(connectionUUID))
	c := mustID(connection.Open(connectionID, investor, "mock", "item-1", "Banco Mock", at))
	h := mustID(holding.Open(mustID(holding.NewID(holdingUUID)), investor, connectionID, "cdb-1", "CDB", holding.FixedIncome, shared.BRL))
	amount := mustID(shared.NewMoney(1000, shared.BRL))
	h.Record(mustID(holding.NewPositionSnapshot(shared.DateOf(at), amount, amount, shared.ZeroMoney(shared.BRL))))
	h.Register(mustID(holding.NewMovement("mv-1", holding.Contribution, amount, at)))
	return slices.Concat(c.RecordedEvents(), h.RecordedEvents(), assessedFee(investor).RecordedEvents(), assessedProfile(investor).RecordedEvents())
}

func assessedProfile(investor shared.InvestorID) *profile.InvestorProfile {
	answers := profile.NewAnswers(profile.Growth, profile.NewFinancialSituation(profile.ReserveKept, profile.OverFiveYears), profile.Experienced)
	return mustID(profile.Assess(investor, answers, at))
}

func assessedFee(investor shared.InvestorID) *fee.Assessment {
	first := shared.DateOf(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	last := shared.DateOf(time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC))
	var positions []holding.RecordedPosition
	for day, cents := range map[shared.Date]int64{first: 100000, last: 110000} {
		amount := shared.BRL.Cents(cents)
		positions = append(positions, holding.RecordedPosition{Holding: mustID(holding.NewID(holdingUUID)), Snapshot: mustID(holding.NewPositionSnapshot(day, amount, amount, shared.BRL.Cents(0)))})
	}
	publishedAfterwards := benchmark.NewDailyRates(benchmark.NewDailyRate(shared.DateOf(at), shared.ZeroRate()))
	input := fee.Input{Portfolio: mustID(performance.Track(positions, nil)), Benchmark: "CDI", Rates: publishedAfterwards}
	return mustID(fee.Assess(mustID(fee.NewID(assessmentUUID)), investor, fee.FirstProgress(first), input, fee.DefaultSchedule(), fee.ChargingDisabled{}, at))
}

func TestDispatch(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{ReplaceAttr: withoutTime}))
	dispatcher := eventlog.New(log)

	dispatcher.Dispatch(t.Context(), append(recordedEvents(t), unknown{}))

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	tests := []struct {
		name string
		line int
		want map[string]any
	}{
		{"should log that an institution was connected", 0, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "InstitutionConnected", "occurred_at": "2026-12-11T10:00:00Z",
			"connection_id": connectionUUID.String(), "investor_id": investorUUID.String(), "provider": "mock", "institution_name": "Banco Mock",
		}},
		{"should log that a position was recorded, without its value", 1, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "PositionRecorded", "occurred_at": "2026-12-11T00:00:00Z",
			"holding_id": holdingUUID.String(), "investor_id": investorUUID.String(), "as_of": "2026-12-11",
		}},
		{"should log that a movement was registered, without its amount", 2, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "MovementRegistered", "occurred_at": "2026-12-11T10:00:00Z",
			"holding_id": holdingUUID.String(), "investor_id": investorUUID.String(), "reference": "mv-1", "kind": "contribution",
		}},
		{"should log that the fee of a semester was assessed and that charging is disabled, without its amounts", 3, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "PerformanceFeeAssessed", "occurred_at": "2026-12-11T10:00:00Z",
			"assessment_id": assessmentUUID.String(), "investor_id": investorUUID.String(), "semester": "2026-H1", "charging": "disabled",
		}},
		{"should log that the profile of an investor was assessed, without the answers", 4, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "InvestorProfileAssessed", "occurred_at": "2026-12-11T10:00:00Z",
			"investor_id": investorUUID.String(), "risk_profile": "bold", "valid_until": "2028-12-10",
		}},
		{"should log an event it has no mapper for with its name only", 5, map[string]any{
			"level": "INFO", "msg": "domain event", "event": "SomethingHappened", "occurred_at": "2026-12-11T10:00:00Z",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]any
			if err := json.Unmarshal([]byte(lines[tt.line]), &got); err != nil {
				t.Fatalf("line %d is not JSON: %v", tt.line, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("line %d mismatch (-want +got):\n%s", tt.line, diff)
			}
		})
	}
}

func withoutTime(_ []string, attribute slog.Attr) slog.Attr {
	if attribute.Key == slog.TimeKey {
		return slog.Attr{}
	}
	return attribute
}
