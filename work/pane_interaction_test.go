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
	oldSecond := drawings(a)[0].Pts[1]

	if d, h := a.drawingAt(x+80, y+40); d == nil || h != 1 {
		t.Fatalf("the endpoint grip was not hit: d=%v h=%d", d != nil, h)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x + 80, Y: y + 40, Button: 0, Clicks: 1})
	if a.drag != dragDrawing || a.handle != 1 {
		t.Fatalf("endpoint not taken: drag=%d handle=%d", a.drag, a.handle)
	}
	rev := a.activeCell().dataRevision.Peek()
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x + 80, Y: y + 70, Button: 0})
	if got := a.activeCell().dataRevision.Peek(); got == rev {
		t.Fatal("the base was not repainted after moving the endpoint")
	}
	m, _, _ := a.mapperForPane(pane)
	want := m.snap(x+80, y+70-py, magnet{}).P
	got := drawings(a)[0]
	if got.Pts[0] != first {
		t.Fatalf("the first anchor moved: %+v -> %+v", first, got.Pts[0])
	}
	if got.Pts[1] == oldSecond || math.Abs(got.Pts[1].P-want) > 1e-4 {
		t.Fatalf("the endpoint did not follow the pointer: %v, want %g", got.Pts[1], want)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x + 80, Y: y + 70, Button: 0})
	got = drawings(a)[0]
	if got.Pts[0] != first || math.Abs(got.Pts[1].P-want) > 1e-4 {
		t.Fatalf("after release the trend is wrong: first %v second %v want %g", got.Pts[0], got.Pts[1], want)
	}
}

// Fresh profiles have both new tools on the favorites bar, and so do older
// profiles saved before they existed. Once added, a custom list the user
// changed is never rewritten.
func TestTriangleFavoriteMigration(t *testing.T) {
	want := []string{"trend", "triangle", "hline", "rect", "fib", "long", "short", "vprange"}
	if got := parseSettings([]byte("{}")).FavTools; !slices.Equal(got, want) {
		t.Fatalf("default favorites %v, want %v", got, want)
	}
	old := parseSettings([]byte(`{"FavTools":["trend","hline"]}`))
	wantOld := []string{"trend", "triangle", "hline", "vprange"}
	if !slices.Equal(old.FavTools, wantOld) {
		t.Fatalf("old favorites %v, want %v", old.FavTools, wantOld)
	}
	custom := parseSettings([]byte(`{"FavTools":["trend","hline"],"FavTriangleAdded":true,"FavVPRangeAdded":true}`))
	if slices.Contains(custom.FavTools, "triangle") || slices.Contains(custom.FavTools, "vprange") || len(custom.FavTools) != 2 {
		t.Fatalf("a migrated custom list was changed: %v", custom.FavTools)
	}
}

// A fresh profile shows both new tools on the favorites bar.
func TestTriangleOnTheDefaultFavBar(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	for _, label := range []string{"常用 三角形", "常用 固定范围成交量分布"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("%q is not on the favorites bar", label)
		}
	}
}

// The user's profile has the drawing column folded away: the fixed range
// volume profile must still be reachable from the favorites bar.
func TestVPRangeOnSavedProfileFavBar(t *testing.T) {
	a := testAppFrom(parseSettings([]byte(`{"FavTools":["trend","triangle","hline","rect","fib","long","short"],"FavTriangleAdded":true}`)))
	tt := newTester(a, true)
	if _, ok := tt.Find("常用 固定范围成交量分布"); !ok {
		t.Fatalf("the profile did not gain vprange: %v", a.set.FavTools)
	}
}
