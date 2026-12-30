package main

import (
	"strconv"
	"strings"
	"testing"
)

// Right-click on an indicator pane must prefill the indicator alert with the
// value under the pointer, not the last value of the series.
func TestRSIPaneContextAlertUsesClickLevel(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	a.set.Alerts = nil
	pane := strconv.FormatInt(ind.ID, 10)
	kind := kindOfMust(t, "rsi")
	m, py, ok := a.mapperForPane(pane)
	if !ok {
		t.Fatal("no pane mapper")
	}
	localY := m.h / 2
	wantLevel := m.sc.at(localY, m.ax)
	wantText := a.valueTextPrec(kind, wantLevel, ind.precision(kind))
	last := a.seriesFor(ind).at(0, len(a.bars)-1)
	if wantText == a.valueTextPrec(kind, last, ind.precision(kind)) {
		t.Fatal("test level equals the last series value")
	}
	x, y := win(a, 300, py+localY)
	tt.RightClickAt(testPoint(x, y))
	tt.Frame()
	if err := tt.ChooseMenuItem("添加警报"); err != nil {
		t.Fatalf("%v in %v", err, tt.Menu())
	}
	tt.Frame()
	tt.Frame()
	// RSI now has three plots (RSI, slow EMA, fast EMA); the closest one to
	// the click wins, while the level must still be the clicked one.
	if !strings.HasPrefix(a.af.target, "plot:"+pane+":") {
		t.Fatalf("target %q, want a plot of pane %s", a.af.target, pane)
	}
	if a.af.price != wantText {
		t.Fatalf("form price %q, want the clicked level %q", a.af.price, wantText)
	}
}

// The resolver used for the resize cursor and for starting a drag agrees on
// both pane alert lines and price alert lines.
func TestAlertLineHoverResolver(t *testing.T) {
	a, _, ind := rsiAlertApp(t)
	pane := strconv.FormatInt(ind.ID, 10)
	m, py, _ := a.mapperForPane(pane)
	y := py + m.y(77)
	id, indID, item, ok := a.hitAlertLine(300+a.plotOffset(), y)
	if !ok || id != 7 || indID != ind.ID || item != 0 {
		t.Fatalf("pane line not resolved: id=%d ind=%d item=%d ok=%v", id, indID, item, ok)
	}
	if _, _, _, ok := a.hitAlertLine(300+a.plotOffset(), y+30); ok {
		t.Fatal("a point off the pane alert line resolved as a hit")
	}

	p := savedApp(t)
	p.set.Magnet = false
	price := p.bars[500].C
	p.set.Alerts = []priceAlert{{ID: 9, Symbol: p.symbol, Price: price, Cond: "cross", Active: true}}
	newTester(p, true)
	pm := p.mapper()
	id, indID, _, ok = p.hitAlertLine(300+p.plotOffset(), pm.y(price))
	if !ok || id != 9 || indID != 0 {
		t.Fatalf("price line not resolved: id=%d ind=%d ok=%v", id, indID, ok)
	}
	if _, _, _, ok := p.hitAlertLine(300+p.plotOffset(), pm.y(price)+30); ok {
		t.Fatal("a point off the price alert line resolved as a hit")
	}
}

// The clicked level follows the pane's displayed scale (manual here), not
// the automatic scale or the last series value.
func TestPaneContextAlertUsesDisplayedScale(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	a.set.Alerts = nil
	pv := a.paneView(ind.ID)
	pv.scale = prices{manual: true, lo: 10, hi: 40}
	tt.Frame()
	pane := strconv.FormatInt(ind.ID, 10)
	m, py, _ := a.mapperForPane(pane)
	localY := m.ax.top + m.ax.band()/2
	want := m.sc.at(localY, m.ax)
	wantText := a.valueTextPrec(kindOfMust(t, "rsi"), want, ind.precision(kindOfMust(t, "rsi")))
	x, y := win(a, 300, py+localY)
	tt.RightClickAt(testPoint(x, y))
	tt.Frame()
	if err := tt.ChooseMenuItem("添加警报"); err != nil {
		t.Fatalf("%v in %v", err, tt.Menu())
	}
	tt.Frame()
	tt.Frame()
	if a.af.target != "plot:"+pane+":0" || a.af.price != wantText {
		t.Fatalf("got target %q price %q, want %q / %q", a.af.target, a.af.price, "plot:"+pane+":0", wantText)
	}
}

// A right-click on a pane with no eligible plot must not offer a price alert.
func TestPaneContextAlertNoPriceFallback(t *testing.T) {
	a, tt, ind := rsiAlertApp(t)
	a.set.Alerts = nil
	ind.setPlotHidden(3, 0, true)
	tt.Frame()
	tt.Frame()
	pane := strconv.FormatInt(ind.ID, 10)
	_, py, _ := a.mapperForPane(pane)
	x, y := win(a, 300, py+60)
	tt.RightClickAt(testPoint(x, y))
	tt.Frame()
	for _, item := range tt.Menu() {
		if strings.HasSuffix(item, "添加警报…") {
			t.Fatalf("a pane right-click offered a price alert %q", item)
		}
	}
	if err := tt.ChooseMenuItem("添加警报"); err != nil {
		return // no eligible target at all: no alert offered
	}
	tt.Frame()
	tt.Frame()
	if a.af.target == "price" {
		t.Fatal("a pane right-click fell back to a price alert")
	}
}
