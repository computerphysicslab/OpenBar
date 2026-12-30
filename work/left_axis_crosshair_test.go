package main

import (
	"fmt"
	"testing"
	"time"

	"candle/market"
)

// TestLeftAxisCrosshairTimeStableAcrossZoom reproduces the reported bug: with
// axisSide=left, drawCrosshair passed an r-relative X to hoverSlot, which
// treats its argument as plot-local. The same candle therefore displayed a
// different time at every zoom level and disagreed with the time axis.
func TestLeftAxisCrosshairTimeStableAcrossZoom(t *testing.T) {
	const m int64 = 60_000
	const witness = 2000
	witnessT := time.Date(2026, 12, 30, 10, 3, 0, 0, time.UTC).UnixMilli()
	bars := make([]market.Bar, 3000)
	for i := range bars {
		t := witnessT + int64(i-witness)*m
		bars[i] = market.Bar{T: t, O: 48900, H: 48950, L: 48800, C: 48920, V: 10}
	}
	bars[witness].H = 48995.00

	for _, side := range []string{"left", "right"} {
		for _, spacing := range []float32{20, 10, 2, 0.5} {
			t.Run(fmt.Sprintf("%s/%.1fpx", side, spacing), func(t *testing.T) {
				a := testApp()
				a.set.Chart.Zone, a.set.Chart.Weekday = "UTC", false
				a.set.Chart.AxisSide = side
				a.bars, a.interval = bars, "1m"
				a.plotW, a.plotH, a.boxH = 1000, 500, 600
				a.view = view{spacing: spacing, offset: float32(witness) + 60 - float32(len(bars)-1)}
				a.clampView(&a.view, a.plotW, len(bars))

				// r-relative X of the witness bar as painted by drawChartBase.
				hx := a.plotOffset() + a.view.x(witness, a.plotW, len(bars))
				wantTime := a.set.Chart.crossTime(bars[witness].T, m)
				slot, ts := a.crosshairSlot(hx) // production path used by drawCrosshair
				if slot != witness || ts != bars[witness].T {
					t.Fatalf("spacing %.1f: slot=%d t=%d, want %d / %d", spacing, slot, ts, witness, bars[witness].T)
				}
				if got := a.set.Chart.crossTime(ts, m); got != wantTime {
					t.Fatalf("spacing %.1f: crossTime=%q, want %q", spacing, got, wantTime)
				}
			})
		}
	}
}
