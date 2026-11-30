package decision

import (
	"math"
	"nofx/logger"
	"nofx/market"
	"slices"
	"sort"
	"time"
)

// StrategyAScanState belongs to one trader and is used only by its decision loop.
type StrategyAScanState struct {
	lastCycle int
	regime    string
	skips     int
}

func (s *StrategyAScanState) evaluate(ctx *Context, now time.Time) *logger.FlatScanResult {
	if len(ctx.Positions) > 0 {
		*s = StrategyAScanState{}
		return nil
	}
	scan := &logger.FlatScanResult{}
	regime := GetBTCMarketStructure(ctx)
	incomplete := ctx.flatScanDataIncomplete || len(ctx.MarketDataMap) == 0
	for sym, data := range ctx.MarketDataMap {
		side, usable := strictScanSignal(data, now)
		if !usable {
			incomplete = true
			continue
		}
		scan.Checked++
		if side != "" {
			scan.Matches = append(scan.Matches, sym+":"+side)
		}
	}
	sort.Strings(scan.Matches)
	switch {
	case ctx.PositionsUnconfirmed:
		scan.Reason = "positions_unconfirmed"
	case incomplete || regime == "":
		scan.Reason = "incomplete_scan_data"
	case len(scan.Matches) > 0:
		scan.Reason = "signal"
	case s.regime == "" || ctx.CallCount != s.lastCycle+1:
		scan.Reason = "initial_scan"
	case regime != s.regime:
		scan.Reason = "btc_regime_change"
	case s.skips >= 3:
		scan.Reason = "periodic_review"
	default:
		scan.Reason = "no_signal"
		scan.Skipped = true
	}
	if scan.Skipped {
		s.skips++
	} else {
		s.skips = 0
	}
	s.regime, s.lastCycle = regime, ctx.CallCount
	return scan
}

func strictScanSignal(data *market.Data, now time.Time) (string, bool) {
	if data == nil || data.StrategyAScan == nil || data.IntradaySeries == nil || data.LongerTermContext == nil {
		return "", false
	}
	w, b, lt := data.StrategyAScan, data.IntradaySeries, data.LongerTermContext
	age := now.Sub(time.UnixMilli(w.CloseTime))
	i := w.Index
	if age < 0 || age > 3*time.Minute || i < 6 || i >= len(b.MidPrices) || len(b.MACDValues) != len(b.MidPrices) || len(b.EMA20Values) != len(b.MidPrices) {
		return "", false
	}
	prices := b.MidPrices[i-6 : i+1]
	for _, v := range prices {
		if !(v > 0) || math.IsInf(v, 0) {
			return "", false
		}
	}
	for _, v := range []float64{lt.EMA20, lt.EMA50, w.High4h, w.Low4h, b.EMA20Values[i], b.EMA20Values[i-1]} {
		if !(v > 0) || math.IsInf(v, 0) {
			return "", false
		}
	}
	delta := b.MACDValues[i] - b.MACDValues[i-1]
	if math.IsNaN(delta) || math.IsInf(delta, 0) || w.High4h <= w.Low4h {
		return "", false
	}
	prev, close := prices[5], prices[6]
	location := (close - w.Low4h) / (w.High4h - w.Low4h)
	if delta > 0 {
		cross := prev <= w.High4h && close > w.High4h
		reclaim := prev <= b.EMA20Values[i-1] && close > b.EMA20Values[i]
		if cross || (lt.EMA20 > lt.EMA50 && location < 0.75 && (close > slices.Max(prices[:6]) || reclaim)) {
			return "long", true
		}
	} else if delta < 0 {
		cross := prev >= w.Low4h && close < w.Low4h
		reject := prev >= b.EMA20Values[i-1] && close < b.EMA20Values[i]
		if cross || (lt.EMA20 < lt.EMA50 && location > 0.25 && (close < slices.Min(prices[:6]) || reject)) {
			return "short", true
		}
	}
	return "", true
}
