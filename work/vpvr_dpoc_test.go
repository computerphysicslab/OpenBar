package main

import (
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"candle/market"
)

func dpocBars() []market.Bar {
	return []market.Bar{
		{T: 60_000, O: 11, H: 12, L: 10, C: 11, V: 5},
		{T: 120_000, O: 15, H: 18, L: 14, C: 16, V: 7},
		{T: 180_000, O: 9, H: 11, L: 8, C: 10, V: 3},
	}
}

func vpvrInd(dpoc, anchor bool) *indicator {
	return &indicator{Kind: "vpvr", Params: []float64{24, 70, 30, 1, boolNum(dpoc), boolNum(anchor)}}
}

func boolNum(on bool) float64 {
	if on {
		return 1
	}
	return 0
}

// With one row, each prefix's POC is the centre of that prefix's whole
// [low,high] range: 11, 14, 13 — not a flat 13 from the finished profile.
func TestDevelopingPOCHandComputed(t *testing.T) {
	got := computeDevelopingPOC(dpocBars(), 1)
	want := []float64{11, 14, 13}
	if len(got) != len(want) {
		t.Fatalf("%d points, want %d", len(got), len(want))
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("point %d = %v, want %v", i, got[i], want[i])
		}
	}
}

// Every point is the POC of computeVPVR over the prefix ending there, and
// the last point equals the drawn profile's POC.
func TestDevelopingPOCMatchesPrefixes(t *testing.T) {
	bars := fakeBars(12, 60_000)
	const rows = 10
	got := computeDevelopingPOC(bars, rows)
	if len(got) != len(bars) {
		t.Fatalf("%d points for %d bars", len(got), len(bars))
	}
	for i := range bars {
		want := computeVPVR(bars[:i+1], rows, 70).POC
		if math.IsNaN(want) {
			if !math.IsNaN(got[i]) {
				t.Fatalf("point %d = %v, want NaN", i, got[i])
			}
			continue
		}
		if math.Abs(got[i]-want) > 1e-9 {
			t.Fatalf("point %d = %v, want %v", i, got[i], want)
		}
	}
	last := computeVPVR(bars, rows, 70).POC
	if math.Abs(got[len(got)-1]-last) > 1e-9 {
		t.Fatalf("terminal DPOC %v, profile POC %v", got[len(got)-1], last)
	}
}

// Anchoring freezes a range by timestamps: bars added before or after it
// cannot extend it.
func TestVPVRAnchorAppendAndPrepend(t *testing.T) {
	bars := dpocBars()
	ind := vpvrInd(false, true)
	ind.VPVRAnchor = vpvrCaptureAnchor(bars, 2, "BTCUSDT", "1m")
	if ind.VPVRAnchor == nil || ind.VPVRAnchor.FirstT != bars[1].T || ind.VPVRAnchor.LastT != bars[2].T {
		t.Fatalf("anchor %+v", ind.VPVRAnchor)
	}
	want := computeVPVR(bars[1:3], 24, 70)

	grown := append([]market.Bar{}, bars...)
	grown = append(grown, market.Bar{T: 240_000, O: 10, H: 11, L: 9, C: 10, V: 4})
	grown = append([]market.Bar{{T: 0, O: 10, H: 12, L: 9, C: 11, V: 2}}, grown...)
	lo, hi, status := vpvrSpan(ind, grown, 0, len(grown)-1, "BTCUSDT", "1m")
	if status != vpvrAnchored || grown[lo].T != bars[1].T || grown[hi].T != bars[2].T {
		t.Fatalf("span [%d,%d] status=%d", lo, hi, status)
	}
	prof := computeVPVR(grown[lo:hi+1], 24, 70)
	if prof.POC != want.POC || prof.TotalVol != want.TotalVol || prof.VAH != want.VAH {
		t.Fatalf("anchored profile changed: %+v vs %+v", prof, want)
	}
}

// An anchor is bound to a symbol and period, and needs both exact ends.
func TestVPVRAnchorSeriesAndMissingEndpoint(t *testing.T) {
	bars := dpocBars()
	ind := vpvrInd(false, true)
	ind.VPVRAnchor = vpvrCaptureAnchor(bars, 2, "BTCUSDT", "1m")

	if _, _, status := vpvrSpan(ind, bars, 0, 2, "BTCUSDT", "5m"); status != vpvrOtherSeries {
		t.Fatalf("other period status %d", status)
	}
	if _, _, status := vpvrSpan(ind, bars, 0, 2, "ETHUSDT", "1m"); status != vpvrOtherSeries {
		t.Fatalf("other symbol status %d", status)
	}
	missing := []market.Bar{bars[0], bars[2]}
	if _, _, status := vpvrSpan(ind, missing, 0, 1, "BTCUSDT", "1m"); status != vpvrMissing {
		t.Fatalf("missing end status %d", status)
	}
	if _, _, status := vpvrSpan(ind, bars, 0, 2, "BTCUSDT", "1m"); status != vpvrAnchored {
		t.Fatalf("restored status %d", status)
	}
}

// The accumulator is reused on an unchanged redraw and on an append, but an
// edit inside what it consumed rebuilds it. VA and colour changes do not
// affect the numeric curve.
func TestVPVRCacheDirtyRange(t *testing.T) {
	a := withIndicators("vpvr")
	ind := a.indicators[0]
	if len(ind.Params) < 6 {
		ind.Params = append(ind.Params, make([]float64, 6-len(ind.Params))...)
	}
	ind.Params[4], ind.Params[5] = 1, 0 // dpoc on, anchoring off
	bars := fakeBars(20, 60_000)

	first := a.vpvrDPOC(&ind, bars, 5, 10)
	memo := func() *dpocMemo {
		m, ok := a.renderState().dpoc[ind.ID]
		if !ok {
			t.Fatal("no dpoc cache entry")
		}
		return &m
	}
	if memo().acc.n != 6 || len(first) != 6 {
		t.Fatalf("acc.n=%d points=%d", memo().acc.n, len(first))
	}
	saved := memo().acc.points
	again := a.vpvrDPOC(&ind, bars, 5, 10)
	if &again[0] != &saved[0] {
		t.Fatal("an unchanged redraw rebuilt the curve")
	}
	// A longer range continues the same accumulator, keeping old points.
	grown := append([]market.Bar{}, bars...)
	grown = append(grown, market.Bar{T: bars[19].T + 60_000, O: 1, H: 2, L: 1, C: 2, V: 9})
	more := a.vpvrDPOC(&ind, grown, 5, 11)
	if len(more) != 7 || !slices.Equal(more[:6], saved) {
		t.Fatalf("append rebuilt or lost points: %d", len(more))
	}
	// An interior edit invalidates it.
	edited := append([]market.Bar{}, grown...)
	edited[7].V *= 3
	if rebuilt := a.vpvrDPOC(&ind, edited, 5, 11); &rebuilt[0] == &saved[0] {
		t.Fatal("an interior edit did not rebuild the curve")
	}
	// Changing the value area leaves the numeric curve alone.
	ind.Params[1] = 80
	va := a.vpvrDPOC(&ind, edited, 5, 11)
	if &va[0] != &a.renderState().dpoc[ind.ID].acc.points[0] {
		t.Fatal("VA change rebuilt the curve")
	}
}

// An old indicator with four inputs keeps visible mode and DPOC off; an
// anchor round-trips through JSON.
func TestVPVRLegacyJSON(t *testing.T) {
	var old indicator
	if err := json.Unmarshal([]byte(`{"ID":1,"Kind":"vpvr","Params":[24,70,30,1]}`), &old); err != nil {
		t.Fatal(err)
	}
	st := vpvrParams(&old)
	if st.rows != 24 || st.vaPct != 70 || st.widthPct != 30 || !st.showVA || st.dpoc || st.anchor {
		t.Fatalf("legacy params %+v", st)
	}
	if _, _, status := vpvrSpan(&old, dpocBars(), 0, 2, "BTCUSDT", "1m"); status != vpvrVisible {
		t.Fatalf("legacy status %d", status)
	}
	old.VPVRAnchor = &vpvrAnchor{FirstT: 60_000, LastT: 180_000, Symbol: "BTCUSDT", Period: "1m"}
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var back indicator
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.VPVRAnchor == nil || *back.VPVRAnchor != *old.VPVRAnchor {
		t.Fatalf("anchor round trip: %+v", back.VPVRAnchor)
	}
}

// Both new switches are reachable from the indicator's 输入 page, and
// turning anchoring on captures the range there and then.
func TestVPVRAnchorAndDPOCUI(t *testing.T) {
	a := withIndicators("vpvr")
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	ind := &a.indicators[0]
	a.openIndicator(ind.ID)
	tt.Frame()
	tt.Frame()
	click(t, tt, "输入")
	click(t, tt, "显示发展中 POC")
	click(t, tt, "锚定到最后一根K线")
	click(t, tt, "确认")
	if len(ind.Params) < 6 || ind.Params[4] == 0 || ind.Params[5] == 0 {
		t.Fatalf("switches not saved: %v", ind.Params)
	}
	if ind.VPVRAnchor == nil || ind.VPVRAnchor.Symbol != a.symbol || ind.VPVRAnchor.Period != a.interval {
		t.Fatalf("anchor not captured on toggle: %+v", ind.VPVRAnchor)
	}
}
