package performance_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

type point struct {
	Day   shared.Date
	Value shared.Money
	Flow  shared.Money
	Index shared.Rate
}

func pointOf(p performance.Point) point {
	return point{p.Day(), p.Value(), p.Flow(), p.Index()}
}

func pointsOf(series performance.Series) []point {
	var got []point
	series.Each(func(p performance.Point) { got = append(got, pointOf(p)) })
	return got
}

func TestTrack(t *testing.T) {
	tests := []struct {
		name        string
		positions   []holding.RecordedPosition
		movements   []holding.RecordedMovement
		want        []point
		wantLeftOut int
	}{
		{
			name:      "should compound a holding that grows from 1000.00 to 1010.00 into the index 101000/100000 = 101/100",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(2), 101000)},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(101000), brl(0), rate(101, 100)},
			},
		},
		{
			name:      "should take a contribution out of the return: (151500 - 50000) / 100000 = 203/200",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(3), 151500)},
			movements: []holding.RecordedMovement{moved(cdb, holding.Contribution, 50000, december(2))},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(3), brl(151500), brl(50000), rate(203, 200)},
			},
		},
		{
			name: "should count a movement on a valuation day in the sub-period that ends on it only: (150500 - 50000) / 100000 = 201/200, then 152005/150500 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(cdb, december(2), 150500),
				position(cdb, december(3), 152005),
			},
			movements: []holding.RecordedMovement{moved(cdb, holding.Contribution, 50000, december(2))},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(150500), brl(50000), rate(201, 200)},
				{december(3), brl(152005), brl(0), rate(20301, 20000)},
			},
		},
		{
			name:      "should take a withdrawal and a paid income as money out: (100500 + 20000 + 1000) / 120000 = 81/80",
			positions: []holding.RecordedPosition{position(cdb, december(1), 120000), position(cdb, december(2), 100500)},
			movements: []holding.RecordedMovement{
				moved(cdb, holding.Withdrawal, 20000, december(2)),
				moved(cdb, holding.Income, 1000, december(2)),
			},
			want: []point{
				{december(1), brl(120000), brl(0), rate(1, 1)},
				{december(2), brl(100500), brl(-21000), rate(81, 80)},
			},
		},
		{
			name:      "should take a transfer in as money in and a transfer out as money out: (121000 - 30000 + 10000) / 100000 = 101/100",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(2), 121000)},
			movements: []holding.RecordedMovement{
				moved(cdb, holding.TransferIn, 30000, december(2)),
				moved(cdb, holding.TransferOut, 10000, december(2)),
			},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(121000), brl(20000), rate(101, 100)},
			},
		},
		{
			name:      "should not count a tax as a flow, so it lowers the return: 99000 / 100000 = 99/100",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(2), 99000)},
			movements: []holding.RecordedMovement{moved(cdb, holding.Tax, 1000, december(2))},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(99000), brl(0), rate(99, 100)},
			},
		},
		{
			name:      "should leave out the movements on or before the first snapshot of the holding: 101000 / 100000 = 101/100",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(2), 101000)},
			movements: []holding.RecordedMovement{
				moved(cdb, holding.Contribution, 100000, november(20)),
				moved(cdb, holding.Contribution, 5000, december(1)),
			},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(101000), brl(0), rate(101, 100)},
			},
		},
		{
			name: "should count a holding that appears later as a contribution of its first value: (151000 - 50000) / 100000 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(cdb, december(3), 101000),
				position(fund, december(3), 50000),
			},
			movements: []holding.RecordedMovement{
				moved(fund, holding.Contribution, 50000, december(2)),
				moved(fund, holding.Contribution, 50000, december(3)),
			},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(3), brl(151000), brl(50000), rate(101, 100)},
			},
		},
		{
			name: "should not count a holding of the first tracked day as a contribution: (101000 + 50500) / 150000 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(2), 101000),
				position(fund, december(2), 50500),
			},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(2), brl(151500), brl(0), rate(101, 100)},
			},
		},
		{
			name: "should take a holding that drops to zero without a withdrawal as withdrawn at its previous value: (101000 + 50000) / 150000 = 151/150",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(3), 101000),
				position(fund, december(3), 0),
			},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(3), brl(101000), brl(-50000), rate(151, 150)},
			},
		},
		{
			name: "should take the registered withdrawal of a holding that drops to zero: (101000 + 50500) / 150000 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(3), 101000),
				position(fund, december(3), 0),
			},
			movements: []holding.RecordedMovement{moved(fund, holding.Withdrawal, 50500, december(2))},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(3), brl(101000), brl(-50500), rate(101, 100)},
			},
		},
		{
			name: "should not withdraw implicitly a holding that paid income in the sub-period: (101000 + 500) / 150000 = 203/300",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(3), 101000),
				position(fund, december(3), 0),
			},
			movements: []holding.RecordedMovement{moved(fund, holding.Income, 500, december(2))},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(3), brl(101000), brl(-500), rate(203, 300)},
			},
		},
		{
			name: "should still withdraw implicitly a holding that only paid a tax: (101000 + 50000) / 150000 = 151/150",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(3), 101000),
				position(fund, december(3), 0),
			},
			movements: []holding.RecordedMovement{moved(fund, holding.Tax, 100, december(2))},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(3), brl(101000), brl(-50000), rate(151, 150)},
			},
		},
		{
			name: "should skip the return of a sub-period that starts at zero and still count its flow: 1 x 1 x 20200/20000 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(cdb, december(2), 0),
				position(fund, december(3), 20000),
				position(fund, december(4), 20200),
			},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(0), brl(-100000), rate(1, 1)},
				{december(3), brl(20000), brl(20000), rate(1, 1)},
				{december(4), brl(20200), brl(0), rate(101, 100)},
			},
		},
		{
			name: "should carry the latest snapshot of a holding to the days it was not read: 151000/150000 x 151500/151000 = 101/100",
			positions: []holding.RecordedPosition{
				position(cdb, december(1), 100000),
				position(fund, december(1), 50000),
				position(cdb, december(2), 101000),
				position(fund, december(3), 50500),
			},
			want: []point{
				{december(1), brl(150000), brl(0), rate(1, 1)},
				{december(2), brl(151000), brl(0), rate(151, 150)},
				{december(3), brl(151500), brl(0), rate(101, 100)},
			},
		},
		{
			name: "should leave out and count the holdings in another currency",
			positions: []holding.RecordedPosition{
				positionIn(shared.USD, etf, november(30), 4000),
				position(cdb, december(1), 100000),
				positionIn(shared.USD, etf, december(1), 5000),
				position(cdb, december(2), 101000),
				positionIn(shared.USD, etf, december(2), 9000),
			},
			movements: []holding.RecordedMovement{movedIn(shared.USD, etf, holding.Contribution, 4000, december(2))},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(101000), brl(0), rate(101, 100)},
			},
			wantLeftOut: 1,
		},
		{
			name:      "should leave out a movement after the last valuation day",
			positions: []holding.RecordedPosition{position(cdb, december(1), 100000), position(cdb, december(2), 101000)},
			movements: []holding.RecordedMovement{moved(cdb, holding.Contribution, 9999, december(5))},
			want: []point{
				{december(1), brl(100000), brl(0), rate(1, 1)},
				{december(2), brl(101000), brl(0), rate(101, 100)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			series, err := performance.Track(tt.positions, tt.movements)
			if err != nil {
				t.Fatalf("Track() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, pointsOf(series), moneyOptions); diff != "" {
				t.Errorf("Track() points mismatch (-want +got):\n%s", diff)
			}
			if got := series.HoldingsLeftOut(); got != tt.wantLeftOut {
				t.Errorf("HoldingsLeftOut() = %d, want %d", got, tt.wantLeftOut)
			}
		})
	}
}

func TestTrackRefuses(t *testing.T) {
	tests := []struct {
		name      string
		positions []holding.RecordedPosition
	}{
		{"should refuse a portfolio without snapshots", nil},
		{"should refuse a portfolio without snapshots in reais", []holding.RecordedPosition{positionIn(shared.USD, etf, december(1), 5000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := performance.Track(tt.positions, nil); !errors.Is(err, performance.ErrNotTracked) {
				t.Errorf("Track() error = %v, want ErrNotTracked", err)
			}
		})
	}
}

func carriedSeries() performance.Series {
	return must(performance.Track([]holding.RecordedPosition{
		position(cdb, december(1), 100000),
		position(fund, december(1), 50000),
		position(cdb, december(2), 101000),
		position(fund, december(3), 50500),
	}, nil))
}

func TestSeriesAt(t *testing.T) {
	tests := []struct {
		name string
		day  shared.Date
		want point
	}{
		{"should answer the first tracked day with the index 1", december(1), point{december(1), brl(150000), brl(0), rate(1, 1)}},
		{"should answer a valuation day", december(2), point{december(2), brl(151000), brl(0), rate(151, 150)}},
		{"should answer a later day with the last valuation before it", december(10), point{december(3), brl(151500), brl(0), rate(101, 100)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := carriedSeries().At(tt.day)
			if err != nil {
				t.Fatalf("At(%v) error = %v", tt.day, err)
			}
			if diff := cmp.Diff(tt.want, pointOf(got), moneyOptions); diff != "" {
				t.Errorf("At(%v) mismatch (-want +got):\n%s", tt.day, diff)
			}
		})
	}
	t.Run("should refuse a day before the first tracked day", func(t *testing.T) {
		if _, err := carriedSeries().At(november(30)); !errors.Is(err, performance.ErrNotTracked) {
			t.Errorf("At(november 30) error = %v, want ErrNotTracked", err)
		}
	})
	t.Run("should tell the first tracked day", func(t *testing.T) {
		if got := carriedSeries().TrackedSince(); !got.Equal(december(1)) {
			t.Errorf("TrackedSince() = %v, want 2026-12-01", got)
		}
	})
}
