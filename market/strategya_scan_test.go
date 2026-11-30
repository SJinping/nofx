package market

import (
	"testing"
	"time"
)

func TestStrategyAScanRangeAtRollover(t *testing.T) {
	boundary := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)
	bars := func(n int, period time.Duration) []Kline {
		ks := make([]Kline, n+1)
		for i := range ks {
			start := boundary.Add(time.Duration(i-n) * period)
			ks[i] = Kline{OpenTime: start.UnixMilli(), CloseTime: start.Add(period).UnixMilli() - 1, Close: 100, High: 102, Low: 98}
		}
		return ks
	}
	m, h := bars(80, 3*time.Minute), bars(59, 4*time.Hour)
	h[len(h)-2].High = 160
	w := strategyAScanWindow(m, h, 10, boundary)
	if w == nil || w.Index != 8 || w.High4h != 102 {
		t.Fatalf("trigger must not raise its own boundary: %+v", w)
	}
	w = strategyAScanWindow(m, h, 10, boundary.Add(3*time.Minute))
	if w == nil || w.Index != 9 || w.High4h != 160 {
		t.Fatalf("new period must use prior closed 4h range: %+v", w)
	}
	m[len(m)-3].OpenTime++
	if w := strategyAScanWindow(m, h, 10, boundary); w != nil {
		t.Fatalf("broken candles: %+v", w)
	}
}
