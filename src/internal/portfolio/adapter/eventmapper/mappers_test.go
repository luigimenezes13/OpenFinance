package eventmapper_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/luigimenezes13/OpenFinance/src/internal/outbox"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/adapter/eventmapper"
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

func TestMappers(t *testing.T) {
	mappers, err := outbox.NewMappers(eventmapper.All()...)
	if err != nil {
		t.Fatalf("NewMappers() error = %v", err)
	}
	recorded := recordedEvents(t)
	tests := []struct {
		name       string
		event      events.Event
		wantName   string
		occurredAt time.Time
		payload    string
	}{
		{"should map that an institution was connected", recorded[0], "InstitutionConnected", at,
			`{"connection_id":"` + connectionUUID.String() + `","investor_id":"` + investorUUID.String() + `","provider":"mock","institution_name":"Banco Mock"}`},
		{"should map that a position was recorded, without its value", recorded[1], "PositionRecorded", time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
			`{"holding_id":"` + holdingUUID.String() + `","investor_id":"` + investorUUID.String() + `","as_of":"2026-12-11"}`},
		{"should map that a movement was registered, without its amount", recorded[2], "MovementRegistered", at,
			`{"holding_id":"` + holdingUUID.String() + `","investor_id":"` + investorUUID.String() + `","reference":"mv-1","kind":"contribution"}`},
		{"should map that the fee of a semester was assessed and that charging is disabled, without its amounts", recorded[3], "PerformanceFeeAssessed", at,
			`{"assessment_id":"` + assessmentUUID.String() + `","investor_id":"` + investorUUID.String() + `","semester":"2026-H1","charging":"disabled"}`},
		{"should map that the profile of an investor was assessed, without the answers", recorded[4], "InvestorProfileAssessed", at,
			`{"investor_id":"` + investorUUID.String() + `","risk_profile":"bold","valid_until":"2028-12-10"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mappers.Seal(tt.event)

			if err != nil {
				t.Fatalf("Seal() error = %v", err)
			}
			want := outbox.Envelope{ID: got.ID, Name: tt.wantName, Version: 1, OccurredAt: tt.occurredAt, Payload: []byte(tt.payload)}
			if diff := cmp.Diff(want, got, cmp.Transformer("text", func(payload json.RawMessage) string { return string(payload) })); diff != "" {
				t.Errorf("Seal() mismatch (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("should map every event of the portfolio", func(t *testing.T) {
		want := []string{"InstitutionConnected", "InvestorProfileAssessed", "MovementRegistered", "PerformanceFeeAssessed", "PositionRecorded"}
		if diff := cmp.Diff(want, mappers.EventNames()); diff != "" {
			t.Errorf("EventNames() mismatch (-want +got):\n%s", diff)
		}
	})
}
