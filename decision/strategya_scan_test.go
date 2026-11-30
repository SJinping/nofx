package decision

import (
	"math"
	"nofx/market"
	"testing"
	"time"
)

func strictFixture(now time.Time) *market.Data {
	return &market.Data{StrategyAScan: &market.StrategyAScanWindow{Index: 6, CloseTime: now.UnixMilli(), Low4h: 80, High4h: 120},
		IntradaySeries:    &market.IntradayData{MidPrices: []float64{100, 100, 100, 100, 100, 100, 101}, EMA20Values: []float64{100, 100, 100, 100, 100, 100, 100}, MACDValues: []float64{0, 0, 0, 0, 0, 0, 1}},
		LongerTermContext: &market.LongerTermData{EMA20: 101, EMA50: 100, MarketStructure: "uptrend"}}
}

func TestStrictSignal(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name   string
		change func(*market.Data)
		side   string
		usable bool
	}{
		{"long", func(d *market.Data) {}, "long", true},
		{"short", func(d *market.Data) {
			d.IntradaySeries.MidPrices[6] = 99
			d.IntradaySeries.MACDValues[6] = -1
			d.LongerTermContext.EMA20 = 99
		}, "short", true},
		{"at_space_limit", func(d *market.Data) { d.IntradaySeries.MidPrices[6] = 110 }, "", true},
		{"reclaim_without_breakout", func(d *market.Data) { d.IntradaySeries.MidPrices[0] = 105 }, "long", true},
		{"boundary_against_trend", func(d *market.Data) { d.IntradaySeries.MidPrices[6] = 121; d.LongerTermContext.EMA20 = 95 }, "long", true},
		{"short_boundary", func(d *market.Data) { d.IntradaySeries.MidPrices[6] = 79; d.IntradaySeries.MACDValues[6] = -1 }, "short", true},
		{"no_momentum", func(d *market.Data) { d.IntradaySeries.MACDValues[6] = 0 }, "", true},
		{"stale", func(d *market.Data) { d.StrategyAScan.CloseTime = now.Add(-4 * time.Minute).UnixMilli() }, "", false},
		{"invalid", func(d *market.Data) { d.IntradaySeries.MACDValues[6] = math.NaN() }, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := strictFixture(now)
			tc.change(d)
			s, ok := strictScanSignal(d, now)
			if s != tc.side || ok != tc.usable {
				t.Fatalf("got %q %v", s, ok)
			}
		})
	}
}

func TestStrategyAFlatScanCycles(t *testing.T) {
	now := time.Now()
	d := strictFixture(now)
	d.IntradaySeries.MACDValues[6] = 0
	ctx := &Context{MarketDataMap: map[string]*market.Data{"BTCUSDT": d}}
	var state StrategyAScanState
	for _, reason := range []string{"initial_scan", "no_signal", "no_signal", "no_signal", "periodic_review"} {
		ctx.CallCount++
		got := state.evaluate(ctx, now)
		if got.Reason != reason || got.Skipped != (reason == "no_signal") {
			t.Fatalf("cycle %d: %+v", ctx.CallCount, got)
		}
	}
	d.LongerTermContext.MarketStructure = "range"
	ctx.CallCount++
	if got := state.evaluate(ctx, now); got.Reason != "btc_regime_change" {
		t.Fatal(got)
	}
	ctx.MarketDataMap["ETHUSDT"] = strictFixture(now)
	ctx.CallCount++
	if got := state.evaluate(ctx, now); got.Skipped || len(got.Matches) != 1 || got.Matches[0] != "ETHUSDT:long" {
		t.Fatal(got)
	}
	ctx.flatScanDataIncomplete = true
	ctx.CallCount++
	if got := state.evaluate(ctx, now); got.Reason != "incomplete_scan_data" || got.Skipped {
		t.Fatal(got)
	}
	ctx.PositionsUnconfirmed = true
	ctx.CallCount++
	if got := state.evaluate(ctx, now); got.Reason != "positions_unconfirmed" {
		t.Fatal(got)
	}
	ctx.Positions = []PositionInfo{{Symbol: "BTCUSDT"}}
	if got := state.evaluate(ctx, now); got != nil {
		t.Fatal(got)
	}
}

func TestStrategyAUnconfirmedEmptySnapshot(t *testing.T) {
	ctx := &Context{StrategyAScan: &StrategyAScanState{}, PositionsUnconfirmed: true}
	if shouldSkipLLMNoMarketData(ctx) {
		t.Fatal("uncertain position bypassed review through empty-context shortcut")
	}
}
