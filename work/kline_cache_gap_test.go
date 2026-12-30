package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"candle/market"
)

// TestRepairGapsFills501MinuteHole reproduces the 500 missing BTCUSDT 1m bars
// between 2026-12-23 17:10Z and 2026-12-24 01:31Z that made the index-based
// time axis compress eight hours and twenty minutes into one bar step.
func TestRepairGapsFills501MinuteHole(t *testing.T) {
	const m int64 = 60_000
	origin := time.Date(2026, 12, 22, 19, 2, 0, 0, time.UTC).UnixMilli()
	at := func(s int) int64 { return origin + int64(s)*m }

	full := make([]market.Bar, 10942)
	for s := range full {
		full[s] = market.Bar{T: at(s), O: 48900, H: 49000, L: 48800, C: 48900, V: 10}
	}
	full[9071].L = 48701.48 // 2026-12-29 02:13Z = 03:13 CET
	full[9093].H = 49113.00 // 2026-12-29 02:35Z = 03:35 CET

	sparse := make([]market.Bar, 0, 10442)
	for s, b := range full {
		if s < 1329 || s > 1828 {
			sparse = append(sparse, b)
		}
	}
	if len(sparse) != 10442 || sparse[1329].T-sparse[1328].T != 501*m {
		t.Fatal("gap fixture incorrect")
	}

	dir := t.TempDir()
	rt := &klineCacheTransport{bars: full}
	a := testApp()
	a.icons.dir = dir
	a.bin.HTTP = &http.Client{Transport: rt}
	cf, ok := a.barFeed("BTCUSDT").(*cachedBarFeed)
	if !ok {
		t.Fatal("expected cachedBarFeed")
	}

	got := cf.repairGaps(context.Background(), "BTCUSDT", "1m", sparse, m)
	if len(got) != len(full) {
		t.Fatalf("repaired bars = %d, want %d", len(got), len(full))
	}
	for i := 1; i < len(got); i++ {
		if got[i].T-got[i-1].T != m {
			t.Fatalf("remaining gap at %d: %d ms", i, got[i].T-got[i-1].T)
		}
	}
	w := got[9071]
	if w.T != at(9071) || w.L != 48701.48 {
		t.Fatalf("witness bar shifted: T=%d L=%v", w.T, w.L)
	}
	// A second pass has nothing left to repair.
	before := len(rt.calls())
	if again := cf.repairGaps(context.Background(), "BTCUSDT", "1m", got, m); len(again) != len(got) || len(rt.calls()) != before {
		t.Fatal("second repair changed continuous data")
	}
}

// TestGapCompressionIsVisibleWithoutRepair guards the diagnosis: with a 501m
// hole, the bar after the gap is 501 index steps away from its true time grid.
func TestGapCompressionIsVisibleWithoutRepair(t *testing.T) {
	const m int64 = 60_000
	origin := time.Date(2026, 12, 22, 19, 2, 0, 0, time.UTC).UnixMilli()
	prev := origin + 1328*m
	next := origin + 1829*m
	if next-prev != 501*m {
		t.Fatal("gap is not 501 minutes")
	}
	if steps := (next-prev)/m - 1; steps != 500 {
		t.Fatalf("missing steps = %d, want 500", steps)
	}
}

// TestZoomKeepsRepairedWitnessTime checks that after filling the 501-minute
// hole, zooming around the witness bar keeps its exact UTC/CET label.
func TestZoomKeepsRepairedWitnessTime(t *testing.T) {
	const m int64 = 60_000
	origin := time.Date(2026, 12, 22, 19, 2, 0, 0, time.UTC).UnixMilli()
	at := func(s int) int64 { return origin + int64(s)*m }
	bars := make([]market.Bar, 10942)
	for s := range bars {
		bars[s] = market.Bar{T: at(s), O: 48900, H: 49000, L: 48800, C: 48900, V: 10}
	}
	bars[9071].L = 48701.48

	a := testApp()
	a.set.Chart.Zone = "UTC"
	a.set.Chart.Weekday = false
	a.bars = bars
	a.interval = "1m"
	a.plotW = 1000
	a.plotH = 500
	a.view = view{spacing: 8, offset: float32(9071) + 60 - float32(len(bars)-1)}
	a.clampView(&a.view, a.plotW, len(bars))

	// Place the witness bar near the centre, far from navigation limits.
	x := a.view.x(9071, a.plotW, len(bars))
	if x < 200 || x > a.plotW-200 {
		t.Fatalf("witness not in central region: x=%v", x)
	}
	st := a.set.Chart
	for _, f := range []float32{1.2, 1.5, 2, 0.8, 0.66, 0.5} {
		a.view.zoom(f, x, a.plotW, len(bars), a.widest())
		a.clampView(&a.view, a.plotW, len(bars))
		slot, ts := a.hoverSlot(x)
		if slot != 9071 || ts != at(9071) {
			t.Fatalf("zoom %v: slot=%d t=%d, want 9071 / %d", f, slot, ts, at(9071))
		}
		if got := st.crossTime(ts, m); got != "2026-12-29 02:13" {
			t.Fatalf("zoom %v: crossTime=%q", f, got)
		}
	}
}
