package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Moving previews the level; the model keeps the confirmed value until a
// valid release commits it once.
func TestAlertDragPreviewAndSingleCommit(t *testing.T) {
	a := savedApp(t)
	a.set.Magnet = false
	price := a.bars[500].C
	a.set.Alerts = []priceAlert{{ID: 7, Symbol: a.symbol, Price: price, Cond: "cross", Active: true}}
	a.alertID = 7
	tt := newTester(a, true)
	m := a.mapper()
	x, y := float32(300), m.y(price)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y + 30, Button: 0})
	if a.alertDrag == nil || a.alertDrag.value == price {
		t.Fatal("no provisional value")
	}
	if a.set.Alerts[0].Price != price {
		t.Fatalf("the confirmed value changed during the drag: %v", a.set.Alerts[0].Price)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y + 40, Button: 0})
	if a.set.Alerts[0].Price != price {
		t.Fatal("a second move changed the confirmed value")
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y + 40, Button: 0})
	if a.alertDrag != nil || a.drag != dragNone {
		t.Fatal("drag session not cleared")
	}
	if a.set.Alerts[0].Price == price {
		t.Fatal("release did not commit the new value")
	}
}

// A live tick crossing only the provisional value must not fire the alert
// being edited, while an unrelated alert still fires normally.
func TestAlertDragTickDoesNotFireEdited(t *testing.T) {
	a := savedApp(t)
	a.set.Magnet = false
	confirmed, other := 77.0, 70.0
	a.set.Alerts = []priceAlert{
		{ID: 7, Symbol: a.symbol, Price: confirmed, Cond: "cross", Active: true},
		{ID: 8, Symbol: a.symbol, Price: other, Cond: "cross", Active: true},
	}
	a.alertID = 8
	a.scale = prices{manual: true, lo: 60, hi: 90} // put 77 in the test plot
	tt := newTester(a, true)
	m := a.mapper()
	y77 := m.y(confirmed)
	if y77 < 0 || y77 > m.h {
		t.Fatal("77 out of the test plot")
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: y77, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: m.y(69), Button: 0})
	if a.alertDrag == nil || a.alertDrag.id != 7 {
		t.Fatal("did not take alert 7")
	}
	a.notices = nil
	a.alertPrev[a.symbol] = 71
	a.checkAlerts(a.symbol, 69) // crosses the provisional 69–70, not the confirmed 77
	foundOther := false
	for _, n := range a.notices {
		if strings.Contains(n.text, "70") {
			foundOther = true
		}
	}
	if len(a.notices) != 1 || !foundOther {
		t.Fatalf("expected only alert 8 (70) to fire, got %+v", a.notices)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: m.y(69), Button: 0})
}

// Cancel (or a lost pointer-up) restores the original value with no session
// left behind, for both price and pane alerts.
func TestAlertDragCancelRestoresOriginal(t *testing.T) {
	// Price alert.
	a := savedApp(t)
	a.set.Magnet = false
	confirmed := a.bars[500].C
	a.set.Alerts = []priceAlert{{ID: 7, Symbol: a.symbol, Price: confirmed, Cond: "cross", Active: true}}
	a.alertID = 7
	tt := newTester(a, true)
	m := a.mapper()
	y := m.y(confirmed)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: y + 30, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerCancel, X: 300, Y: y + 30, Button: 0})
	if a.set.Alerts[0].Price != confirmed || a.alertDrag != nil || a.drag != dragNone {
		t.Fatalf("cancel did not roll back: %+v drag=%d", a.set.Alerts[0], a.drag)
	}

	// Pane alert.
	a2, tt2, ind := rsiAlertApp(t)
	pane := strconv.FormatInt(ind.ID, 10)
	pm, py, _ := a2.mapperForPane(pane)
	pyLine := py + pm.y(77)
	feedPlot(tt2, a2, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: pyLine, Button: 0, Clicks: 1})
	feedPlot(tt2, a2, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: pyLine + 22, Button: 0})
	feedPlot(tt2, a2, ui.PointerEvent{Kind: ui.PointerCancel, X: 300, Y: pyLine + 22, Button: 0})
	if a2.set.Alerts[0].Price != 77 || a2.alertDrag != nil || a2.drag != dragNone {
		t.Fatalf("pane cancel did not roll back: %+v", a2.set.Alerts[0])
	}
}

// Changing context mid-gesture discards the edit instead of writing a stale
// level onto a different market or interval.
func TestAlertDragContextChangedDiscards(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	pane := strconv.FormatInt(ind.ID, 10)
	pm, py, _ := a.mapperForPane(pane)
	y := py + pm.y(77)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: y, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: 300, Y: y + 22, Button: 0})
	a.interval = "4h" // context changed while the gesture is open
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: y + 22, Button: 0})
	if a.set.Alerts[0].Price != 77 || a.alertDrag != nil || a.drag != dragNone {
		t.Fatalf("stale context committed: %+v", a.set.Alerts[0])
	}
}
