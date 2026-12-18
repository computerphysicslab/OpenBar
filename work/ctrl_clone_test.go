package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Ctrl+press on a drawing clones it and drags the clone; the original stays
// untouched, as in TradingView. Cmd is left alone so it still inverts the
// magnet on macOS.
func TestCtrlPressClonesAndDrags(t *testing.T) {
	a, tt := drawApp(t)
	a.pickTool("trend")
	clickWith(tt, a, 0, 300, 200)
	clickWith(tt, a, 0, 500, 120)
	wantOriginal := cloneDrawing(drawings(a)[0])
	originalID := wantOriginal.ID
	m := a.mapper()
	x, y := m.xy(wantOriginal.Pts[0])
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y, Button: -1, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x + 60, Y: y + 40, Button: 0, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x + 60, Y: y + 40, Button: 0, Mods: ui.Ctrl})

	ds := drawings(a)
	if len(ds) != 2 {
		t.Fatalf("%d drawings after Ctrl+drag, want 2", len(ds))
	}
	if ds[0].ID != originalID || !samePoints(ds[0].Pts, wantOriginal.Pts) {
		t.Fatalf("the original moved: %+v", ds[0])
	}
	clone := ds[1]
	if clone.ID == originalID || a.sel != clone.ID {
		t.Fatalf("clone ID %d, selected %d, original %d", clone.ID, a.sel, originalID)
	}
	if math.Abs(float64(clone.Pts[0].P-wantOriginal.Pts[0].P)) < 1 {
		t.Fatalf("clone was not dragged: %+v", clone.Pts)
	}
}

func samePoints(a, b []point) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
