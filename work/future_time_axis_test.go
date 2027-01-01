package main

import (
	"slices"
	"testing"
	"time"

	"candle/market"
)

func minuteBarsEndingAt(end time.Time, n int) []market.Bar {
	bars := make([]market.Bar, n)
	for i := range bars {
		t := end.Add(-time.Duration(n-1-i) * time.Minute).UnixMilli()
		bars[i] = market.Bar{T: t, O: 100, H: 101, L: 99, C: 100, V: 10}
	}
	return bars
}

func tickTexts(ts []tick) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.text)
	}
	return out
}

func TestContinuousTimeAxisShowsFutureHourWithRightMargin(t *testing.T) {
	a := testApp()
	a.interval = "1m"
	last := time.Date(2026, 1, 1, 22, 15, 0, 0, time.UTC)
	a.bars = minuteBarsEndingAt(last, 76) // 21:00..22:15
	a.view.spacing = 8
	a.set.Chart.RightBars = 60
	tt := newTester(a, true)
	defer tt.Close()
	a.view.offset = a.home()
	bars, _ := a.displayBars()
	v := a.view
	if !v.hasTime(len(bars)) {
		t.Fatal("expected continuous time map")
	}
	a.clampView(&v, a.plotW, len(bars))
	ticks := timeTicksSlots(bars, v.index(0, a.plotW, len(bars)), v.index(a.plotW, a.plotW, len(bars)), v.tm.ivMs, v.spacing, time.UTC, false)
	if !slices.Contains(tickTexts(ticks), "23:00") {
		t.Fatalf("with 60-bar right margin (plotW=%.0f, offset=%.1f, right=%.1f), future 23:00 tick missing: %v",
			a.plotW, v.offset, v.right(len(bars)), tickTexts(ticks))
	}
	if !slices.Contains(tickTexts(ticks), "22:00") {
		t.Fatalf("hourly 22:00 tick missing: %v", tickTexts(ticks))
	}
	futureSlot := float32(v.tm.slots[len(bars)-1] + 45) // 22:15 + 45m = 23:00
	if got := v.tm.timeAtSlot(futureSlot); got != time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("future slot time = %v", time.UnixMilli(got).UTC())
	}
	// Default 6-bar margin should not show 23:00.
	a.set.Chart.RightBars = 6
	a.view.offset = a.home()
	a.clampView(&a.view, a.plotW, len(bars))
	small := timeTicksSlots(bars, a.view.index(0, a.plotW, len(bars)), a.view.index(a.plotW, a.plotW, len(bars)), a.view.tm.ivMs, a.view.spacing, time.UTC, false)
	if slices.Contains(tickTexts(small), "23:00") {
		t.Fatalf("with 6-bar margin, 23:00 must not appear: %v", tickTexts(small))
	}
}

func TestContinuousTimeAxisKeepsGapsWide(t *testing.T) {
	a := testApp()
	a.interval = "1m"
	base := minuteBarsEndingAt(time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC), 10)
	gapStart := time.UnixMilli(base[len(base)-1].T + 500*60_000)
	after := minuteBarsEndingAt(gapStart.Add(9*time.Minute), 10)
	bars := append(base, after...)
	a.bars = bars
	a.view.spacing = 8
	a.view.offset = 6
	bars, _ = a.displayBars()
	v := a.view
	if !v.hasTime(len(bars)) {
		t.Fatal("expected continuous time map")
	}
	if got, want := v.tm.slots[10]-v.tm.slots[9], float32(500); got != want {
		t.Fatalf("gap slots = %v, want %v", got, want)
	}
	gapPx := v.x(10, 1000, len(bars)) - v.x(9, 1000, len(bars))
	if gapPx < 490*v.spacing {
		t.Fatalf("500-minute gap compressed to %.1f px (want ~500*spacing)", gapPx)
	}
	m := mapper{v: v, w: 1000, bars: bars, iv: v.tm.ivMs}
	if got, want := m.x(bars[10].T), v.x(10, 1000, len(bars)); got < want-0.01 || got > want+0.01 {
		t.Fatalf("drawing mapper x(%d)=%v differs from candle x=%v", bars[10].T, got, want)
	}
}

func TestContinuousTimeAxisCrosshairInFutureMargin(t *testing.T) {
	a := testApp()
	a.interval = "1m"
	last := time.Date(2026, 1, 1, 22, 15, 0, 0, time.UTC)
	a.bars = minuteBarsEndingAt(last, 76)
	a.set.Chart.RightBars = 60
	a.view.spacing = 8
	tt := newTester(a, true)
	defer tt.Close()
	a.view.offset = a.home()
	bars, _ := a.displayBars()
	v := a.view
	a.clampView(&v, a.plotW, len(bars))
	a.view = v
	future := time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC).UnixMilli()
	x := v.xf(v.tm.slots[len(bars)-1]+45, a.plotW, len(bars))
	idx, got := a.hoverSlot(x)
	if got != future {
		t.Fatalf("hover time at 23:00 = %v, want %v", time.UnixMilli(got).UTC(), time.UnixMilli(future).UTC())
	}
	if idx != len(bars)-1 {
		t.Fatalf("future hover bar index = %d, want newest %d", idx, len(bars)-1)
	}
}
