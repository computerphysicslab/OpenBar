package main

import (
	"math"
	"testing"

	mygostyle "github.com/egoist/mygo/style"

	"candle/market"
)

func rsiEmaBars(n int) []market.Bar {
	bars := make([]market.Bar, n)
	price := 100.0
	for i := range bars {
		// Alternating moves of different sizes keep the RSI away from constants.
		step := []float64{1.7, -0.9, 2.3, -1.5, 0.6, -2.1, 1.2, -0.4}[i%8]
		close := price + step
		bars[i] = market.Bar{T: int64(1700000000000 + i*60_000), O: price, H: math.Max(price, close) + 0.2,
			L: math.Min(price, close) - 0.2, C: close, V: 10}
		price = close
	}
	return bars
}

func rsiEmaBuffers(n int) [][]float64 {
	out := make([][]float64, 5)
	for i := range out {
		out[i] = make([]float64, n)
	}
	return out
}

func rsiEmaCloseSrc(b []market.Bar) func(int) float64 {
	return func(i int) float64 { return b[i].C }
}

func TestRSIEMAWarmupAndSeed(t *testing.T) {
	bars := rsiEmaBars(80)
	out := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30, 3, 5}, out, 0)
	rsi, slow, fast := out[0], out[1], out[2]

	for i := 0; i < 14; i++ {
		if !math.IsNaN(rsi[i]) {
			t.Fatalf("RSI at %d should be NaN", i)
		}
	}
	for i := 14; i <= 15; i++ {
		if !math.IsNaN(fast[i]) {
			t.Fatalf("fast EMA at %d should be NaN (warm-up)", i)
		}
	}
	wantFast := (rsi[14] + rsi[15] + rsi[16]) / 3
	if math.Abs(fast[16]-wantFast) > 1e-12 {
		t.Fatalf("fast seed = %v, want SMA %v", fast[16], wantFast)
	}
	for i := 14; i <= 17; i++ {
		if !math.IsNaN(slow[i]) {
			t.Fatalf("slow EMA at %d should be NaN (warm-up)", i)
		}
	}
	wantSlow := (rsi[14] + rsi[15] + rsi[16] + rsi[17] + rsi[18]) / 5
	if math.Abs(slow[18]-wantSlow) > 1e-12 {
		t.Fatalf("slow seed = %v, want SMA %v", slow[18], wantSlow)
	}
}

func TestRSIEMAAlignmentAndBounds(t *testing.T) {
	bars := rsiEmaBars(120)
	out := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30, 4, 9}, out, 0)
	rsi, slow, fast := out[0], out[1], out[2]
	for j, arr := range out {
		if len(arr) != len(bars) {
			t.Fatalf("buffer %d length %d, want %d", j, len(arr), len(bars))
		}
	}
	fastAlpha, slowAlpha := 2/5.0, 2/10.0
	for i := 14; i < len(bars); i++ {
		if rsi[i] < 0 || rsi[i] > 100 {
			t.Fatalf("RSI out of range at %d: %v", i, rsi[i])
		}
		if i > 17 && math.Abs(fast[i]-(fastAlpha*rsi[i]+(1-fastAlpha)*fast[i-1])) > 1e-12 {
			t.Fatalf("fast EMA recurrence broken at %d", i)
		}
		if i > 22 && math.Abs(slow[i]-(slowAlpha*rsi[i]+(1-slowAlpha)*slow[i-1])) > 1e-12 {
			t.Fatalf("slow EMA recurrence broken at %d", i)
		}
		if i > 17 && (fast[i] < 0 || fast[i] > 100) {
			t.Fatalf("fast EMA out of range at %d: %v", i, fast[i])
		}
		if i > 22 && (slow[i] < 0 || slow[i] > 100) {
			t.Fatalf("slow EMA out of range at %d: %v", i, slow[i])
		}
	}
	// Period 1 must equal the RSI itself.
	one := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30, 1, 1}, one, 0)
	for i := 14; i < len(bars); i++ {
		if math.Abs(one[2][i]-rsi[i]) > 1e-12 || math.Abs(one[1][i]-rsi[i]) > 1e-12 {
			t.Fatalf("period 1 EMA differs from RSI at %d", i)
		}
	}
}

func TestRSIEMALiveMatchesFull(t *testing.T) {
	bars := rsiEmaBars(60)
	params := []float64{14, 70, 30, 3, 5}
	full := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), params, full, 0)

	for _, cut := range []int{13, 14, 16, 18, 30, 59} {
		inc := rsiEmaBuffers(len(bars))
		copy(inc[0][:cut], full[0][:cut])
		copy(inc[1][:cut], full[1][:cut])
		copy(inc[2][:cut], full[2][:cut])
		copy(inc[3][:cut], full[3][:cut])
		copy(inc[4][:cut], full[4][:cut])
		calcRSI(bars, rsiEmaCloseSrc(bars), params, inc, cut)
		for j := range full {
			for i := range bars {
				a, b := full[j][i], inc[j][i]
				if math.IsNaN(a) && math.IsNaN(b) {
					continue
				}
				if math.IsNaN(a) || math.IsNaN(b) || math.Abs(a-b) > 1e-11 {
					t.Fatalf("cut=%d buffer=%d i=%d: full=%v inc=%v", cut, j, i, a, b)
				}
			}
		}
	}
}

func TestRSILegacyParamsMigration(t *testing.T) {
	bars := rsiEmaBars(60)
	legacy, padded := rsiEmaBuffers(len(bars)), rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30}, legacy, 0)
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30, 9, 21}, padded, 0)
	for j := range legacy {
		for i := range bars {
			a, b := legacy[j][i], padded[j][i]
			if math.IsNaN(a) && math.IsNaN(b) {
				continue
			}
			if math.IsNaN(a) || math.IsNaN(b) || math.Abs(a-b) > 1e-12 {
				t.Fatalf("legacy mismatch buffer=%d i=%d: %v vs %v", j, i, a, b)
			}
		}
	}

	custom := hexColor(mygostyle.Hex("#ff0000"))
	ind := indicator{Kind: "rsi", Params: []float64{14, 80, 25}, Colors: []hexColor{custom}}
	if !ind.fix() {
		t.Fatal("rsi kind not found")
	}
	want := []float64{14, 80, 25, 9, 21}
	if len(ind.Params) != len(want) {
		t.Fatalf("params = %v, want %v", ind.Params, want)
	}
	for i := range want {
		if ind.Params[i] != want[i] {
			t.Fatalf("params = %v, want %v", ind.Params, want)
		}
	}
	kind, _ := kindOf("rsi")
	if len(ind.Colors) != 3 || ind.Colors[0] != custom || ind.color(kind, 1) == (mygostyle.Color{}) || ind.color(kind, 2) == (mygostyle.Color{}) {
		t.Fatalf("colors = %v", ind.Colors)
	}
}

func TestRSIPaneFixedDomain(t *testing.T) {
	a := withIndicators("rsi")
	ind := &a.indicators[0]
	tt := newTester(a, true)
	tt.Frame()
	pv := a.paneView(ind.ID)
	if pv.shown.lo != 0 || pv.shown.hi != 100 {
		t.Fatalf("RSI pane domain = %v..%v, want 0..100", pv.shown.lo, pv.shown.hi)
	}
}
