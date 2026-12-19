package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// A Ctrl clone begun on the candles keeps the price scale even when the
// pointer crosses into an indicator pane.
func TestCtrlCloneAcrossSeparatorKeepsOriginScale(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	m := a.mapper()
	x, y := float32(300), m.y(m.sc.at(200, m.ax))
	a.pickTool("hline")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y, Button: 0})
	want := drawings(a)[0].Pts[0].P

	_, panes := a.layout(a.boxH - timeH)
	toY := panes[0].y + panes[0].h/2
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y, Button: -1, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: toY, Button: 0, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: toY, Button: 0, Mods: ui.Ctrl})

	ds := drawings(a)
	if len(ds) != 2 || ds[0].PaneID != "" || ds[1].PaneID != "" {
		t.Fatalf("clone did not stay on the candles: %+v", ds)
	}
	got := ds[1].Pts[0].P
	if math.Abs(got-m.sc.at(toY, m.ax)) > math.Abs(got)*1e-6+1e-6 {
		t.Fatalf("clone used the price scale? got %g, want %g", got, m.sc.at(toY, m.ax))
	}
	if math.Abs(ds[0].Pts[0].P-want) > 1e-9 {
		t.Fatal("the original moved")
	}
}

// Inserting a clone is one undo step even when it is not moved.
func TestCtrlCloneWithoutMoveUndo(t *testing.T) {
	a, tt := drawApp(t)
	a.pickTool("trend")
	clickWith(tt, a, 0, 300, 200)
	clickWith(tt, a, 0, 500, 120)
	m := a.mapper()
	x, y := m.xy(drawings(a)[0].Pts[0])
	before := len(a.undo)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1, Mods: ui.Ctrl})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y, Button: 0, Mods: ui.Ctrl})
	if len(drawings(a)) != 2 || len(a.undo) != before+1 {
		t.Fatalf("clone without movement: %d drawings, %d undo steps (before %d)", len(drawings(a)), len(a.undo), before)
	}
}

// A filled triangle with collapsed or collinear vertices has no inside to
// capture clicks away from its lines.
func TestTriangleDegenerateHit(t *testing.T) {
	a, tt := drawApp(t)
	a.pickTool("triangle")
	pts := [][2]float32{{300, 300}, {400, 300}, {500, 300}}
	for _, p := range pts {
		clickWith(tt, a, 0, p[0], p[1])
	}
	d := drawings(a)[0]
	d.Back = triOf(true)
	m := a.mapper()
	if hit, _ := a.hitDrawing(m, 400, 250); hit != nil {
		t.Fatalf("a flat filled triangle captured a click off its line: %v", hit)
	}
}

// An alert captured on the candles stays on the price scale when its line
// is dragged into an indicator pane.
func TestMainAlertDragAcrossPaneUsesPriceScale(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	price := a.bars[500].C
	a.set.Alerts = []priceAlert{{ID: 9, Symbol: a.symbol, Price: price, Cond: "cross", Active: true}}
	a.alertID = 9
	tt := newTester(a, true)
	m := a.mapper()
	x, y := float32(300), m.y(price)
	_, panes := a.layout(a.boxH - timeH)
	toY := panes[0].y + panes[0].h/2
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: toY, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: toY, Button: 0})
	want := a.roundPrice(a.symbol, m.sc.at(toY, m.ax))
	if got := a.set.Alerts[0].Price; math.Abs(got-want) > 0.01 {
		t.Fatalf("alert used the pane scale: got %g, want %g", got, want)
	}
}

func TestAlertSoundFalseSaveReload(t *testing.T) {
	a := savedApp(t)
	if parseSettings([]byte(`{"Chart":{"alertSound":false}}`)).Chart.AlertSound {
		t.Fatal("an explicit false did not load")
	}
	a.set.Chart.AlertSound = false
	a.save()
	if loadSettings(a.file).Chart.AlertSound {
		t.Fatal("an explicit false did not survive a save")
	}
}

// The 工具 item announces the action the window will actually perform.
func TestFullscreenEnterLeaveUpdatesMenu(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	a.fullscreen = true
	a.publishUI()
	tt.Frame()
	click(t, tt, "工具")
	if !tt.HasText(lang.T("退出全屏幕")) {
		t.Fatal("the menu still offers Enter while fullscreen")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.fullscreen = false
	a.publishUI()
	tt.Frame()
	click(t, tt, "工具")
	if !tt.HasText(lang.T("进入全屏幕")) {
		t.Fatal("the menu still offers Exit after leaving fullscreen")
	}
}
