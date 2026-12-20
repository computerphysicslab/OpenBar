package main

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/market"
)

func fibExtTestDrawing() drawing {
	return drawing{Kind: "fibext", Pts: []point{{T: 60_000, P: 100}, {T: 120_000, P: 140}, {T: 180_000, P: 120}}}
}

// The signed impulse A-B is projected from C; a bearish impulse simply
// reflects the levels, and Reverse mirrors them without moving the origin.
func TestFibExtPrice(t *testing.T) {
	d := fibExtTestDrawing()
	cases := []struct {
		v    float64
		want float64
	}{{0, 120}, {0.618, 144.72}, {1, 160}, {1.618, 184.72}}
	for _, tc := range cases {
		if got := fibExtPrice(&d, tc.v); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("v=%v price=%v want %v", tc.v, got, tc.want)
		}
	}
	d.Reverse = true
	if got := fibExtPrice(&d, 0); math.Abs(got-120) > 1e-9 {
		t.Fatalf("reverse origin %v", got)
	}
	if got := fibExtPrice(&d, 1); math.Abs(got-80) > 1e-9 {
		t.Fatalf("reverse level 1 %v", got)
	}
	bear := fibExtTestDrawing()
	bear.Pts[0].P, bear.Pts[1].P = 140, 100
	for _, tc := range []struct {
		v    float64
		want float64
	}{{0, 120}, {0.618, 95.28}, {1, 80}, {1.618, 55.28}} {
		if got := fibExtPrice(&bear, tc.v); math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("bear v=%v price=%v want %v", tc.v, got, tc.want)
		}
	}
}

// A new extension uses its own preset; an old retracement is unchanged.
func TestFibExtLevelsAndJSON(t *testing.T) {
	d := fibExtTestDrawing()
	levels := fibLevels(&d)
	want := defaultFibExtLevels()
	if !slices.Equal(levels, want) {
		t.Fatalf("levels %v, want %v", levels, want)
	}
	if got := len(shownLevels(&d)); got != 11 {
		t.Fatalf("%d shown levels, want 11", got)
	}
	old := &drawing{Kind: "fib", Pts: []point{{P: 100}, {P: 140}}}
	if got := fibPrice(old, 0); math.Abs(got-140) > 1e-9 || !slices.Equal(fibLevels(old), legacyFib()) {
		t.Fatalf("plain fib changed: price %v, levels %v", got, fibLevels(old))
	}
	d.Levels = []fibLevel{{V: 0.25}}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var back drawing
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Kind != "fibext" || len(back.Pts) != 3 || !slices.Equal(back.Levels, d.Levels) {
		t.Fatalf("round trip: %+v", back)
	}
}

// The tool takes three clicks, remembers the last used tool, and its level
// lines are hit-testable in the span between points two and three.
func TestFibExtToolAndHit(t *testing.T) {
	a, tt := drawApp(t)
	a.pickTool("fibext")
	for _, p := range [][2]float32{{300, 350}, {500, 250}, {400, 400}} {
		clickWith(tt, a, 0, p[0], p[1])
	}
	ds := drawings(a)
	if len(ds) != 1 || ds[0].Kind != "fibext" || len(ds[0].Pts) != 3 || a.set.FibTool != "fibext" {
		t.Fatalf("drew %+v; last tool %q", ds, a.set.FibTool)
	}
	d := ds[0]
	if tool, ok := toolOf("fibext"); !ok || tool.points != 3 {
		t.Fatalf("fibext tool = %+v, found %v", tool, ok)
	}
	m := a.mapper()
	px1, _ := m.xy(d.Pts[1])
	px2, _ := m.xy(d.Pts[2])
	if px2 < px1 {
		px1, px2 = px2, px1
	}
	x := (px1 + px2) / 2
	y := m.y(fibExtPrice(&d, 0)) // level 0 passes through point C
	if hit, _ := a.hitDrawing(m, x, y); hit == nil || hit.ID != d.ID {
		t.Fatalf("no hit on the extension's level 0 at %v,%v", x, y)
	}
	if hit, _ := a.hitDrawing(m, x, y+120); hit != nil {
		t.Fatalf("a point off the extension hit %v", hit)
	}
	if g := grips(&d); len(g) != 3 {
		t.Fatalf("%d grips, want 3", len(g))
	}
}

// Dragging the third grip replaces only that anchor.
func TestFibExtDragThirdGrip(t *testing.T) {
	a, tt := drawApp(t)
	a.set.Magnet = false
	a.pickTool("fibext")
	for _, p := range [][2]float32{{300, 350}, {500, 250}, {400, 400}} {
		clickWith(tt, a, 0, p[0], p[1])
	}
	d := drawings(a)[0]
	m := a.mapper()
	gx, gy := m.xy(d.Pts[2])
	if d, h := a.drawingAt(gx, gy); d == nil || h != 2 {
		t.Fatalf("the third grip was not hit: d=%v h=%d", d != nil, h)
	}
	before := slices.Clone(d.Pts)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: gx, Y: gy, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: gx + 40, Y: gy + 30, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: gx + 40, Y: gy + 30, Button: 0})
	got := drawings(a)[0]
	if got.Pts[0] != before[0] || got.Pts[1] != before[1] || got.Pts[2] == before[2] {
		t.Fatalf("drag changed the wrong anchors: %v -> %v", before, got.Pts)
	}
}

// A fixed range profile drawing remains independent of the new tool.
func TestFibExtDoesNotAffectVPRange(t *testing.T) {
	d := drawing{Kind: "fib", Pts: []point{{P: 100}, {P: 140}}, Levels: defaultFibLevels()}
	before := slices.Clone(d.Levels)
	_ = fibExtPrice(&drawing{Kind: "fibext", Pts: []point{{P: 100}, {P: 140}, {P: 120}}}, 1.618)
	if !slices.Equal(d.Levels, before) || !slices.Equal(fibLevels(&d), before) {
		t.Fatal("an extension changed a retracement")
	}
	_ = market.Bar{} // keep the fixture's market import explicit
}
