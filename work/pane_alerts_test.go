package main

import (
	"math"
	"strconv"
	"testing"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func rsiAlertApp(t *testing.T) (*application, *ui.Tester, *indicator) {
	t.Helper()
	a := withIndicators("rsi")
	a.file = t.TempDir() + "/settings.json"
	a.set.Magnet = false
	ind := &a.indicators[0]
	a.set.Alerts = []priceAlert{{
		ID: 7, Symbol: a.symbol, Interval: a.interval,
		IndKind: ind.Kind, IndParams: encodeIndParams(ind.Params), IndSource: ind.Source,
		IndID: ind.ID, IndItem: 0, Price: 77, Cond: "up", Active: true,
	}}
	a.alertID = 7
	tt := newTester(a, true)
	return a, tt, ind
}

// An alert's ID pins it to its instance; a legacy alert without one resolves
// only when exactly one matching instance exists.
func TestPaneAlertResolver(t *testing.T) {
	a, _, ind := rsiAlertApp(t)
	al := &a.set.Alerts[0]
	if got := a.paneAlertLevels(ind); len(got) != 1 || got[0].ID != 7 || got[0].Value != 77 {
		t.Fatalf("resolved %+v", got)
	}
	// Legacy JSON without IndID still resolves on a single RSI.
	al.IndID = 0
	if got := a.paneAlertLevels(ind); len(got) != 1 {
		t.Fatalf("legacy alert did not resolve: %+v", got)
	}
	// Two identical RSI instances make the legacy alert ambiguous.
	a.addIndicator(kindOfMust(t, "rsi"))
	if got := a.paneAlertLevels(ind); len(got) != 0 {
		t.Fatalf("ambiguous legacy alert resolved to %+v", got)
	}
	al.IndID = ind.ID
	if got := a.paneAlertLevels(ind); len(got) != 1 {
		t.Fatalf("pinned alert did not resolve: %+v", got)
	}
	if got := a.paneAlertLevels(&a.indicators[1]); len(got) != 0 {
		t.Fatalf("pinned alert leaked to another pane: %+v", got)
	}
	// condition alerts and price alerts are not levels.
	al.Cond = "cond"
	if got := a.paneAlertLevels(ind); len(got) != 0 {
		t.Fatalf("a condition alert became a line: %+v", got)
	}
	al.Cond = "up"
	al.IndItem = 9
	if got := a.paneAlertLevels(ind); len(got) != 0 {
		t.Fatalf("an out-of-range plot became a line: %+v", got)
	}
}

// The level is drawn in the indicator pane (including its own autoscale and
// amber axis tag), not on the candles' price axis, and can be dragged there.
func TestPaneAlertLineAxisAndDrag(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	pane := strconv.FormatInt(ind.ID, 10)
	m, py, ok := a.mapperForPane(pane)
	if !ok {
		t.Fatal("no pane mapper")
	}
	y := py + m.y(77)
	if y < py+8 || y > py+m.h-8 {
		t.Fatalf("alert level 77 not in the pane: y=%v pane [%v,%v]", y, py, py+m.h)
	}
	// Amber dashed line across the pane.
	img := tt.Image()
	wx, wy := win(a, 300, y)
	amber := mygostyle.Color(paletteFor(true).amber)
	found := false
	for dy := -2; dy <= 2 && !found; dy++ {
		for dx := -4; dx <= 4 && !found; dx++ {
			if near8(img.RGBAAt(int(wx)+dx, int(wy)+dy), amber, 90) {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no amber alert line near %v,%v", wx, wy)
	}
	// The amber pill on this pane's right axis.
	axisX, axisY := win(a, a.plotW+2, y)
	if !near8(img.RGBAAt(int(axisX), int(axisY)), amber, 40) {
		t.Fatalf("no amber alert tag on the pane axis at %v,%v", axisX, axisY)
	}

	// Press on the line, drag it down, and commit.
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: y, Button: -1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: y, Button: 0, Clicks: 1})
	if a.drag != dragAlert || a.alertDrag == nil || a.alertDrag.id != 7 || a.alertDrag.indID != ind.ID {
		t.Fatalf("press did not take the pane alert: drag=%d %+v", a.drag, a.alertDrag)
	}
	dy := float32(24)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: y + dy, Button: 0})
	if a.alertDrag == nil || a.alertDrag.value == 77 {
		t.Fatal("the provisional level did not follow the pointer")
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: y + dy, Button: 0})
	want := m.sc.at(m.y(77)+dy, m.ax) // the scale frozen at press
	kind := kindOfMust(t, "rsi")
	if prec := ind.precision(kind); prec >= 0 {
		pow := math.Pow10(prec)
		want = math.Round(want*pow) / pow
	}
	if got := a.set.Alerts[0].Price; math.Abs(got-want) > 1e-3 {
		t.Fatalf("committed level %v, want %v", got, want)
	}
	if a.set.Alerts[0].IndID != ind.ID || a.drag != dragNone || a.alertDrag != nil {
		t.Fatalf("drag state or identity lost: %+v drag=%d", a.set.Alerts[0], a.drag)
	}
}

// A manual pane scale that excludes the alert level must not paint the line
// or pin it to the pane's edge.
func TestPaneAlertManualScaleOutOfRange(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	pv := a.paneView(ind.ID)
	pv.scale = prices{manual: true, lo: 10, hi: 40}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("77"); ok {
		t.Fatal("an out-of-range alert label was painted on a manual scale")
	}
}

// Moving a pane alert's line across a quiet indicator must not fire it:
// committing rebases the crossing baseline to the current value.
func TestPaneAlertDragDoesNotFire(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	bars, _ := a.displayBars()
	s := a.seriesFor(ind)
	cur := s.at(0, len(bars)-1)
	a.indAlertSeen = map[int64]bool{7: true}
	a.indAlertPrev = map[int64]float64{7: cur}
	a.notices = nil
	pane := strconv.FormatInt(ind.ID, 10)
	m, py, _ := a.mapperForPane(pane)
	yLine, yCur := py+m.y(77), py+m.y(cur)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: yLine, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: yCur, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: yCur, Button: 0})
	if len(a.notices) != 0 {
		t.Fatalf("dragging the level fired an alert: %+v", a.notices)
	}
	if got := a.indAlertPrev[7]; math.Abs(got-cur) > 1e-6 {
		t.Fatalf("baseline not rebased: %v, want %v", got, cur)
	}
}
