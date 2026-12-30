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
		step := []float64{1.7, -0.9, 2.3, -1.5, 0.6, -2.1, 1.2, -0.4}[i%8]
		close := price + step
		bars[i] = market.Bar{T: int64(1700000000000 + i*60_000), O: price, H: math.Max(price, close) + 0.2,
			L: math.Min(price, close) - 0.2, C: close, V: 10}
		price = close
	}
	return bars
}

func rsiEmaBuffers(n int) [][]float64 {
	out := make([][]float64, 7)
	for i := range out {
		out[i] = make([]float64, n)
	}
	return out
}

func rsiEmaCloseSrc(b []market.Bar) func(int) float64 {
	return func(i int) float64 { return b[i].C }
}

func rsiEmaParams(fastN, slowN int, gain float64) []float64 {
	return []float64{14, 70, 30, float64(fastN), float64(slowN), gain}
}

// The two projections are anchored to RSI: EMA == close must touch RSI, even
// when RSI is not 50.
func TestRSIEMADistanceAtPrice(t *testing.T) {
	bars := make([]market.Bar, 400)
	for i := range bars {
		bars[i] = market.Bar{T: int64(1700000000000 + i*60_000), O: 100, H: 101, L: 99, C: 100, V: 10}
	}
	out := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), rsiEmaParams(9, 21, 0.375), out, 0)
	for i := 21; i < len(bars); i++ {
		if out[0][i] != 100 { // RSI is 100 on a flat series, not 50
			t.Fatalf("RSI at %d = %v, want 100", i, out[0][i])
		}
		if math.Abs(out[1][i]-100) > 1e-12 || math.Abs(out[2][i]-100) > 1e-12 {
			t.Fatalf("at %d: slow=%v fast=%v, want 100/100 (touching RSI)", i, out[1][i], out[2][i])
		}
	}
}

func TestRSIEMADistanceWarmupAndSeed(t *testing.T) {
	bars := rsiEmaBars(80)
	src := rsiEmaCloseSrc(bars)
	out := rsiEmaBuffers(len(bars))
	calcRSI(bars, src, rsiEmaParams(3, 5, 0.5), out, 0)
	fast, slow := out[2], out[1]
	for i := 0; i < 2; i++ {
		if !math.IsNaN(fast[i]) {
			t.Fatalf("fast projection at %d should be NaN", i)
		}
	}
	for i := 0; i < 4; i++ {
		if !math.IsNaN(slow[i]) {
			t.Fatalf("slow projection at %d should be NaN", i)
		}
	}
	wantFastEma := (src(0) + src(1) + src(2)) / 3
	wantFast := out[0][2] + 0.5*1e4*(wantFastEma-src(2))/src(2)
	if math.Abs(fast[2]-wantFast) > 1e-11 {
		t.Fatalf("fast seed = %v, want %v", fast[2], wantFast)
	}
	wantSlowEma := (src(0) + src(1) + src(2) + src(3) + src(4)) / 5
	wantSlow := out[0][4] + 0.5*1e4*(wantSlowEma-src(4))/src(4)
	if math.Abs(slow[4]-wantSlow) > 1e-11 {
		t.Fatalf("slow seed = %v, want %v", slow[4], wantSlow)
	}
}

func TestRSIEMADistanceSeparation(t *testing.T) {
	bars := rsiEmaBars(400)
	src := rsiEmaCloseSrc(bars)
	const gain = 0.375
	params := rsiEmaParams(76, 334, gain)
	out := rsiEmaBuffers(len(bars))
	calcRSI(bars, src, params, out, 0)
	ema := func(n int) []float64 {
		res := make([]float64, len(bars))
		a := 2 / float64(n+1)
		seed := 0.0
		for i := 0; i < n; i++ {
			seed += src(i)
		}
		seed /= float64(n)
		res[n-1] = seed
		for i := n; i < len(bars); i++ {
			res[i] = a*src(i) + (1-a)*res[i-1]
		}
		return res
	}
	f, s := ema(76), ema(334)
	for i := 334; i < len(bars); i++ {
		r := out[0][i]
		wantFast := r + gain*1e4*(f[i]-src(i))/src(i)
		wantSlow := r + gain*1e4*(s[i]-src(i))/src(i)
		if math.Abs(out[2][i]-wantFast) > 1e-9 || math.Abs(out[1][i]-wantSlow) > 1e-9 {
			t.Fatalf("i=%d: got fast=%v slow=%v, want %v / %v", i, out[2][i], out[1][i], wantFast, wantSlow)
		}
		if got := out[2][i] - out[1][i]; math.Abs(got-gain*1e4*(f[i]-s[i])/src(i)) > 1e-9 {
			t.Fatalf("i=%d separation=%v, want %v", i, got, gain*1e4*(f[i]-s[i])/src(i))
		}
	}
	// High gain must not clip projections into 0..100.
	wide := rsiEmaBuffers(len(bars))
	calcRSI(bars, src, rsiEmaParams(76, 334, 3), wide, 0)
	if math.Abs(wide[1][399]) <= 100 {
		t.Fatalf("projection clipped into 0..100: %v", wide[1][399])
	}
}

func TestRSIEMALiveMatchesFull(t *testing.T) {
	bars := rsiEmaBars(400)
	params := rsiEmaParams(9, 21, 0.375)
	full := rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), params, full, 0)
	for _, cut := range []int{8, 14, 20, 21, 100, 399} {
		inc := rsiEmaBuffers(len(bars))
		for j := range full {
			copy(inc[j][:cut], full[j][:cut])
		}
		calcRSI(bars, rsiEmaCloseSrc(bars), params, inc, cut)
		for j := range full {
			for i := range bars {
				a, b := full[j][i], inc[j][i]
				if math.IsNaN(a) && math.IsNaN(b) {
					continue
				}
				if math.IsNaN(a) || math.IsNaN(b) || math.Abs(a-b) > 1e-9 {
					t.Fatalf("cut=%d buffer=%d i=%d: full=%v inc=%v", cut, j, i, a, b)
				}
			}
		}
	}
}

func TestRSILegacyParamsMigration(t *testing.T) {
	bars := rsiEmaBars(400)
	legacy, padded := rsiEmaBuffers(len(bars)), rsiEmaBuffers(len(bars))
	calcRSI(bars, rsiEmaCloseSrc(bars), []float64{14, 70, 30}, legacy, 0)
	calcRSI(bars, rsiEmaCloseSrc(bars), rsiEmaParams(76, 334, 0.375), padded, 0)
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

	want := []float64{14, 70, 30, 76, 334, 0.375}
	custom := hexColor(mygostyle.Hex("#ff0000"))
	// Auto-padded signature from b24a57e migrates once, idempotently.
	auto := indicator{Kind: "rsi", Params: []float64{14, 70, 30, 9, 21, 0.33}, Colors: []hexColor{custom}}
	if !auto.fix() {
		t.Fatal("rsi kind not found")
	}
	for i := range want {
		if auto.Params[i] != want[i] {
			t.Fatalf("auto-migrated params = %v, want %v", auto.Params, want)
		}
	}
	before := append([]float64(nil), auto.Params...)
	auto.fix()
	for i := range want {
		if auto.Params[i] != before[i] {
			t.Fatalf("second fix changed params: %v -> %v", before, auto.Params)
		}
	}
	// Explicitly edited 9/21 profile stays untouched.
	edited := indicator{Kind: "rsi", Params: []float64{14, 70, 30, 9, 21, 0.5}}
	edited.fix()
	if edited.Params[3] != 9 || edited.Params[4] != 21 || edited.Params[5] != 0.5 {
		t.Fatalf("edited profile overwritten: %v", edited.Params)
	}
	// Short legacy profile receives the new defaults.
	short := indicator{Kind: "rsi", Params: []float64{14, 80, 25}}
	short.fix()
	for i := range want {
		if short.Params[i] != []float64{14, 80, 25, 76, 334, 0.375}[i] {
			t.Fatalf("short params = %v", short.Params)
		}
	}
	kind, _ := kindOf("rsi")
	if len(auto.Colors) != 3 || auto.Colors[0] != custom || auto.color(kind, 1) == (mygostyle.Color{}) || auto.color(kind, 2) == (mygostyle.Color{}) {
		t.Fatalf("colors = %v", auto.Colors)
	}
}
