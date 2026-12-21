package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A long VPVR readout is clipped to a budget from the plot width, so the
// legend row cannot stretch across the candles.
func TestLegendReadoutBudget(t *testing.T) {
	a := withIndicators("vpvr")
	ind := &a.indicators[0]
	if len(ind.Params) < 6 {
		ind.Params = append(ind.Params, make([]float64, 6-len(ind.Params))...)
	}
	ind.Params[4], ind.Params[5] = 1, 1
	ind.VPVRAnchor = &vpvrAnchor{FirstT: 60_000, LastT: 180_000, Symbol: "BTCUSDT", Period: "1h"}
	tt := newTester(a, true)
	budget := max(float32(140), a.plotW*0.55)
	found := false
	for _, label := range tt.Texts() {
		if !strings.HasPrefix(strings.TrimSpace(label), "POC") {
			continue
		}
		r, ok := tt.Find(label)
		if ok {
			found = true
			if r.W > budget+2 {
				t.Fatalf("readout %q is %v wide, budget %v", label, r.W, budget)
			}
		}
	}
	if !found {
		t.Fatal("no POC readout found")
	}
	if a.legendBox.W > a.plotW {
		t.Fatalf("legend box %v wider than the plot %v", a.legendBox.W, a.plotW)
	}
}

// Hovering a legend row does not paint a plate over the candles behind it.
func TestLegendRowHoverDoesNotOccludeCandles(t *testing.T) {
	a := withIndicators("vpvr")
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	row := func() (r ui.Rect) {
		for _, label := range tt.Texts() {
			if strings.HasPrefix(strings.TrimSpace(label), "VPVR") {
				if found, yes := tt.Find(label); yes {
					return found
				}
			}
		}
		t.Fatal("no VPVR legend row")
		return
	}()
	_ = row
	before := vpvrFrame(tt)
	tt.MoveTo(testPoint(row.X+row.W/2, row.Y+row.H/2))
	tt.Frame()
	tt.Frame()
	after := vpvrFrame(tt)
	// The candles to the right of the row, below it, must be untouched.
	x0, y0 := int(row.X+row.W+20), int(row.Y+row.H+6)
	for x := x0; x < x0+40; x++ {
		for y := y0; y < y0+20; y++ {
			if x < 0 || y < 0 || x >= before.Bounds().Dx() || y >= before.Bounds().Dy() {
				continue
			}
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("hover changed pixel %d,%d behind the legend", x, y)
			}
		}
	}
}
