package main

import (
	"fmt"
	"testing"
)

// The editor and the persistence path use the same ceiling; older profiles
// keep their values and an out-of-range one is clamped, not rejected.
func TestVPVRRowsFitAndRoundTrip(t *testing.T) {
	k := kindOfMust(t, "vpvr")
	pd := k.params[0]
	if pd.hi != vpvrMaxRows || pd.def != 24 || pd.lo != 10 {
		t.Fatalf("rows param lo/def/hi = %v/%v/%v", pd.lo, pd.def, pd.hi)
	}
	for _, want := range []float64{10, 24, 120, 256} {
		if got := pd.fit(want); got != want {
			t.Fatalf("fit(%v) = %v", want, got)
		}
	}
	if got := pd.fit(999); got != vpvrMaxRows {
		t.Fatalf("fit(999) = %v, want %v", got, vpvrMaxRows)
	}
	load := func(rows float64) float64 {
		data := fmt.Sprintf(`{"Charts":[{"Symbol":"BTCUSDT","Interval":"1h","Indicators":[{"ID":1,"Kind":"vpvr","Params":[%g,70,30,1]}]}]}`, rows)
		s := parseSettings([]byte(data))
		return s.Charts[0].Indicators[0].Params[0]
	}
	for _, want := range []float64{10, 24, 120, 256} {
		if got := load(want); got != want {
			t.Fatalf("round trip %v -> %v", want, got)
		}
	}
	if got := load(999); got != vpvrMaxRows {
		t.Fatalf("round trip 999 -> %v, want %v", got, vpvrMaxRows)
	}
	s := parseSettings([]byte(`{"Charts":[{"Symbol":"BTCUSDT","Interval":"1h","Indicators":[{"ID":1,"Kind":"vpvr"}]}]}`))
	if got := s.Charts[0].Indicators[0].Params[0]; got != 24 {
		t.Fatalf("missing rows param defaulted to %v", got)
	}
}

// The runtime path has its own cap, so a value that never went through fit
// cannot allocate an unbounded number of bins; the drawing shares it.
func TestVPVRRowsRuntimeCap(t *testing.T) {
	ind := &indicator{Kind: "vpvr", Params: []float64{999, 70, 30, 1, 0, 0}}
	if got := vpvrParams(ind).rows; got != vpvrMaxRows {
		t.Fatalf("runtime rows from 999 = %v, want %v", got, vpvrMaxRows)
	}
	ind.Params[0] = 256
	if got := vpvrParams(ind).rows; got != vpvrMaxRows {
		t.Fatalf("runtime rows from 256 = %v", got)
	}
	d := &drawing{Kind: "vprange", FRVPRows: 999}
	if got := fixedRangeOptions(d).rows; got != vpvrMaxRows {
		t.Fatalf("drawing rows from 999 = %v, want %v", got, vpvrMaxRows)
	}
	bars := fakeBars(5, 60_000)
	prof := computeVPVR(bars, vpvrParams(ind).rows, 70)
	if len(prof.Bins) != vpvrMaxRows {
		t.Fatalf("%d bins, want %d", len(prof.Bins), vpvrMaxRows)
	}
}
