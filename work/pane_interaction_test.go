package main

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
)

func paneForTest(t *testing.T, a *application) (string, float32, float32) {
	t.Helper()
	_, panes := a.layout(a.boxH - timeH)
	if len(panes) == 0 {
		t.Fatal("no indicator pane")
	}
	pane := strconv.FormatInt(a.indicators[panes[0].idx].ID, 10)
	m, py, ok := a.mapperForPane(pane)
	if !ok {
		t.Fatal("pane mapper missing")
	}
	return pane, py, m.y(m.sc.at(m.h/2, m.ax))
}

// The second point of a trend begun in an indicator follows the pointer,
// and the finished line keeps both anchors in that pane's scale.
func TestPaneTrendPreviewAndSecondClick(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	pane, py, value := paneForTest(t, a)
	x, y := float32(300), py+value

	a.pickTool("trend")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x + 80, Y: y + 40, Button: -1})
	if a.creating == nil || a.creating.PaneID != pane {
		t.Fatalf("no preview in the pane: %+v", a.creating)
	}
	m, _, _ := a.mapperForPane(pane)
	if got := a.creating.Pts[1]; math.Abs(got.P-m.sc.at(value+40, m.ax)) > 1e-3 {
		t.Fatalf("preview point = %+v, want pane value %g", got, m.sc.at(value+40, m.ax))
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x + 80, Y: y + 40, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x + 80, Y: y + 40, Button: 0})
	ds := drawings(a)
	if len(ds) != 1 || ds[0].PaneID != pane || len(ds[0].Pts) != 2 {
		t.Fatalf("trend left %+v in pane %q", ds, pane)
	}
}

// The endpoint grip of a pane drawing can be taken and moved; the first
// anchor stays put and the gesture keeps the pane's scale.
func TestPaneTrendHoverAndDragSecondGrip(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	pane, py, value := paneForTest(t, a)
	x, y := float32(300), py+value
	a.pickTool("trend")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x + 80, Y: y + 40, Button: -1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x + 80, Y: y + 40, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x + 80, Y: y + 40, Button: 0})
	first := drawings(a)[0].Pts[0]

	if d, h := a.drawingAt(x+80, y+40); d == nil || h != 1 {
		t.Fatalf("the endpoint grip was not hit: d=%v h=%d", d != nil, h)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x + 80, Y: y + 40, Button: 0, Clicks: 1})
	if a.drag != dragDrawing || a.handle != 1 {
		t.Fatalf("endpoint not taken: drag=%d handle=%d", a.drag, a.handle)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x + 80, Y: y + 70, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x + 80, Y: y + 70, Button: 0})
	got := drawings(a)[0]
	if got.Pts[0] != first {
		t.Fatalf("the first anchor moved: %+v -> %+v", first, got.Pts[0])
	}
	if got.Pts[1] == (point{}) || got.PaneID != pane {
		t.Fatalf("endpoint not moved in its pane: %+v", got)
	}
}

// A fresh profile has the triangle on the favorites bar; a saved custom
// list is never rewritten.
func TestTriangleDefaultFavoritePreservesCustomList(t *testing.T) {
	if !slices.Contains(parseSettings([]byte("{}")).FavTools, "triangle") {
		t.Fatal("a fresh profile has no triangle favorite")
	}
	custom := parseSettings([]byte(`{"FavTools":["trend","hline"]}`))
	if slices.Contains(custom.FavTools, "triangle") || len(custom.FavTools) != 2 {
		t.Fatalf("a saved list was changed: %v", custom.FavTools)
	}
}
