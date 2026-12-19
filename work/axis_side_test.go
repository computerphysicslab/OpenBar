package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/lang"
)

// The axis side is an optional setting: old files use the right, an
// explicit left survives a reload and a bad value is repaired.
func TestAxisSideSetting(t *testing.T) {
	if got := parseSettings([]byte("{}")).Chart.AxisSide; got != "" {
		t.Fatalf("legacy axis side %q, want the right", got)
	}
	a := testApp()
	a.file = t.TempDir() + "/settings.json"
	a.set.Chart.AxisSide = "left"
	a.save()
	if got := loadSettings(a.file).Chart.AxisSide; got != "left" {
		t.Fatalf("axis side lost on reload: %q", got)
	}
	broken := parseSettings([]byte(`{"Chart":{"axisSide":"top"}}`))
	if broken.Chart.AxisSide != "" {
		t.Fatalf("invalid axis side survived: %q", broken.Chart.AxisSide)
	}
}

// With the axis on the left the plot starts after it, the axis buttons
// follow it, and the helpers place labels in the left band.
func TestAxisLeftGeometryAndControls(t *testing.T) {
	a := testApp()
	a.set.Chart.AxisSide = "left"
	tt := newTester(a, true)
	if !a.axisOnLeft() || a.plotOffset() != axisW {
		t.Fatalf("left side not active: %v %g", a.axisOnLeft(), a.plotOffset())
	}
	if a.onAxis(10) != true || a.onAxis(a.plotW+10) != false {
		t.Fatal("onAxis did not flip with the side")
	}
	plot := ui.Rect{X: 100, Y: 0, W: a.plotW, H: a.plotH}
	if got := a.axisX(plot); got != 100-axisW {
		t.Fatalf("axisX = %g, want %v", got, 100-axisW)
	}
	r, ok := tt.Find(lang.T("自动"))
	if !ok {
		t.Fatal("the scale buttons are not shown")
	}
	if r.Center().X > chartLeft(a)+axisW+20 {
		t.Fatalf("scale buttons at %+v did not move to the left axis (chart x %g)", r, chartLeft(a))
	}
}

// A wheel over the left axis scales the candles' prices, as it does over
// the right one; a gesture in the plot still belongs to the plot.
func TestAxisLeftWheelScalesPrices(t *testing.T) {
	a := testApp()
	a.set.Chart.AxisSide = "left"
	tt := newTester(a, true)
	x, y := chartLeft(a)+30, chartTop(a)+200
	tt.Scroll(testPoint(x, y), 0, -notch)
	tt.Frame()
	if !a.scale.manual {
		t.Fatalf("scrolling the left axis did not take manual scale: %+v", a.scale)
	}
	if !strings.Contains(strings.ToLower(a.set.Chart.AxisSide), "left") {
		t.Fatal("the side changed during the gesture")
	}
}
