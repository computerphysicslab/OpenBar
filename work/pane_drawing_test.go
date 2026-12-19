package main

import (
	"fmt"
	"math"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A drawing made in an indicator pane is anchored to that pane's value,
// not to a candle price, and belongs to that pane alone.
func TestPaneDrawingUsesIndicatorScale(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	_, panes := a.layout(a.boxH - timeH)
	if len(panes) == 0 {
		t.Fatal("no indicator pane laid out")
	}
	pn := panes[0]
	pane := strconv.FormatInt(a.indicators[pn.idx].ID, 10)
	m, paneY, okPane := a.mapperForPane(pane)
	if !okPane {
		t.Fatal("pane not found")
	}
	value := m.sc.at(m.h/2, m.ax)
	tol := math.Abs(m.sc.at(m.h/2+1, m.ax) - value)
	x, y := float32(300), paneY+m.y(value)
	if y < paneY || y > paneY+pn.h {
		t.Fatalf("point y=%g outside pane %g..%g", y, paneY, paneY+pn.h)
	}

	a.pickTool("hline")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y, Button: 0})

	ds := drawings(a)
	if len(ds) != 1 || ds[0].PaneID != pane {
		t.Fatalf("drawing left %+v, want one in pane %q", ds, pane)
	}
	if got := ds[0].Pts[0].P; math.Abs(got-value) > tol+1e-6 {
		t.Fatalf("anchored at %g, want the pane value %g (tol %g)", got, value, tol)
	}
}

// A pane drawing is hit and dragged in its pane of origin, never from the
// candles' pane, and moving it uses the pane's scale.
func TestPaneDrawingHitAndDragStayInOrigin(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	_, panes := a.layout(a.boxH - timeH)
	pn := panes[0]
	pane := strconv.FormatInt(a.indicators[pn.idx].ID, 10)
	m, paneY, okPane := a.mapperForPane(pane)
	if !okPane {
		t.Fatal("pane not found")
	}
	value := m.sc.at(m.h/2, m.ax)
	x, y := float32(300), paneY+m.y(value)

	a.pickTool("hline")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y, Button: 0})

	if d, _ := a.hitDrawingIn(m, x, m.y(value), pane); d == nil || d.PaneID != pane {
		t.Fatalf("hit in the pane missed: %v", d)
	}
	if d, _ := a.hitDrawing(a.mapper(), x, y); d != nil {
		t.Fatalf("the pane drawing was selectable from the candles: %v", d)
	}

	dy := float32(20)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y + dy, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y + dy, Button: 0})
	want := m.sc.at(m.y(value)+dy, m.ax)
	if got := drawings(a)[0].Pts[0].P; math.Abs(got-want) > math.Abs(want)*1e-6+1e-6 {
		t.Fatalf("dragged to %g, want %g", got, want)
	}
	if a.dragPaneID != "" {
		t.Fatal("the pane of origin was not cleared on release")
	}
}

// paneId is optional: old files load, and a pane ID survives a round trip.
func TestDrawingSettingsLegacyAndPaneRoundTrip(t *testing.T) {
	a := savedApp(t)
	legacy := parseSettings([]byte(fmt.Sprintf(`{"Drawings":{%q:[{"id":1,"kind":"hline","pts":[{"T":1,"P":2}]}]}}`, a.symbol)))
	if ds := legacy.Drawings[a.symbol]; len(ds) != 1 || ds[0].PaneID != "" {
		t.Fatalf("legacy drawing did not load as a candles' one: %+v", ds)
	}
	a.set.Drawings = map[string][]drawing{a.symbol: {{ID: 2, Kind: "hline", PaneID: "42", Pts: []point{{T: 1, P: 70}}}}}
	a.save()
	loaded := loadSettings(a.file).Drawings[a.symbol]
	if len(loaded) != 1 || loaded[0].PaneID != "42" {
		t.Fatalf("pane ID lost on reload: %+v", loaded)
	}
}
