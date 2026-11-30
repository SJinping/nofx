package market

import (
	"math"
	"time"
)

// StrategyAScanWindow indexes the last closed candle in the existing prompt series.
// The 4h range ends before that 3m candle started, including at a 4h rollover.
type StrategyAScanWindow struct {
	CloseTime int64   `json:"close_time"`
	Index     int     `json:"index"`
	Low4h     float64 `json:"low_4h"`
	High4h    float64 `json:"high_4h"`
}

func strategyAScanWindow(m3, h4 []Kline, points int, asOf time.Time) *StrategyAScanWindow {
	const threeMinutes = int64(3 * time.Minute / time.Millisecond)
	const fourHours = int64(4 * time.Hour / time.Millisecond)
	closed := closedKlinesAt(m3, asOf.UnixMilli())
	if len(closed) < 27 || len(h4) < 50 {
		return nil
	}
	last := closed[len(closed)-1]
	index := points - 1 - (len(m3) - len(closed))
	if index < 6 || asOf.UnixMilli()-last.CloseTime > threeMinutes {
		return nil
	}
	// Reject truncated, discontinuous or malformed indicator inputs.
	for i, k := range closed {
		if !validPrice(k.Close) || k.CloseTime-k.OpenTime+1 != threeMinutes || (i > 0 && k.OpenTime != closed[i-1].CloseTime+1) {
			return nil
		}
	}
	prior := closedKlinesAt(h4, last.OpenTime-1)
	if len(prior) < 20 || last.OpenTime-prior[len(prior)-1].CloseTime > fourHours {
		return nil
	}
	for i, k := range h4 {
		if !validPrice(k.Close) || !validPrice(k.Low) || math.IsInf(k.High, 0) || !(k.Low <= k.Close && k.Close <= k.High) ||
			k.CloseTime-k.OpenTime+1 != fourHours || (i > 0 && k.OpenTime != h4[i-1].CloseTime+1) {
			return nil
		}
	}
	lo, hi := findSupportResistance(prior, 20)
	if !(hi > lo) {
		return nil
	}
	return &StrategyAScanWindow{CloseTime: last.CloseTime, Index: index, Low4h: lo, High4h: hi}
}
