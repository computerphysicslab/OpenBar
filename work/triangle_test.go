package main

import "testing"

// The triangle tool takes three points, draws a closed shape and can be
// selected by clicking any of its sides.
func TestTriangleTool(t *testing.T) {
	a, tt := drawApp(t)
	a.pickTool("triangle")
	for _, p := range [][2]float32{{300, 350}, {500, 250}, {400, 450}} {
		clickWith(tt, a, 0, p[0], p[1])
	}
	ds := drawings(a)
	if len(ds) != 1 || ds[0].Kind != "triangle" || len(ds[0].Pts) != 3 {
		t.Fatalf("triangle left %+v", ds)
	}

	m := a.mapper()
	x0, y0 := m.xy(ds[0].Pts[0])
	x1, y1 := m.xy(ds[0].Pts[1])
	for _, p := range [][2]float32{{x0, y0}, {(x0 + x1) / 2, (y0 + y1) / 2}} {
		d, _ := a.hitDrawing(m, p[0], p[1])
		if d == nil || d.ID != ds[0].ID {
			t.Fatalf("a point on the triangle at %v hit %v", p, d)
		}
	}
	d, _ := a.hitDrawing(m, x0-100, y0-100)
	if d != nil {
		t.Fatal("a point off the triangle selected a drawing")
	}

	if tool, ok := toolOf("triangle"); !ok || tool.points != 3 {
		t.Fatalf("triangle tool = %+v, found %v", tool, ok)
	}
}
