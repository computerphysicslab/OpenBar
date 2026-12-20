package main

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"candle/market"
)

// frvpSpanMapper is deterministic: ten DIPs a bar, prices 90..120.
func frvpSpanMapper(bars []market.Bar) mapper {
	lo, hi := 0.0, 1.0
	if len(bars) > 0 {
		lo, hi = bars[0].L, bars[0].H
		for _, b := range bars {
			lo, hi = min(lo, b.L), max(hi, b.H)
		}
	}
	return mapper{
		v:    view{spacing: 10},
		w:    float32(len(bars)) * 10,
		h:    400,
		bars: bars,
		iv:   3_600_000,
		sc:   prices{lo: lo * 0.99, hi: hi * 1.01},
		ax:   axis{h: 400, top: 0, bottom: 1},
	}
}

func frvpDrawing(t0, t1 int64) *drawing {
	return &drawing{Kind: "vprange", Pts: []point{{T: t0, P: 100}, {T: t1, P: 110}}}
}

func TestFRVPSpanBounds(t *testing.T) {
	bars := fakeBars(20, 3_600_000)
	const iv = int64(3_600_000)
	cases := []struct {
		name           string
		bars           []market.Bar
		t0, t1         int64
		wantI0, wantI1 int
		wantOK         bool
	}{
		{"empty", nil, 0, iv, 0, 0, false},
		{"inverted", bars, bars[10].T, bars[3].T, 3, 10, true},
		{"same bar", bars, bars[5].T, bars[5].T, 5, 5, true},
		{"between timestamps", bars, bars[2].T + iv/2, bars[8].T + iv/2, 3, 8, true},
		{"wholly before", bars, bars[0].T - 10*iv, bars[0].T - iv, 0, 0, false},
		{"wholly after", bars, bars[19].T + iv, bars[19].T + 2*iv, 0, 0, false},
		{"clamped to series", bars, bars[0].T - iv, bars[5].T, 0, 5, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := frvpSpanMapper(tc.bars)
			i0, i1, ok := resolveFRVPSpan(m, frvpDrawing(tc.t0, tc.t1))
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if i0 != tc.wantI0 || i1 != tc.wantI1 {
				t.Fatalf("span [%d,%d], want [%d,%d]", i0, i1, tc.wantI0, tc.wantI1)
			}
			// A resolved span always yields a profile: no one-bar edge case
			// from an anchor outside the series.
			if prof := computeVPVR(tc.bars[i0:i1+1], 24, 70); len(prof.Bins) == 0 {
				t.Fatal("resolved span has no profile")
			}
		})
	}
}

// The two anchors are times: changing only their prices cannot change the
// span or the profile, while a different bar series over the same times
// legitimately reaggregates it.
func TestFRVPTimeAnchorsAcrossPeriods(t *testing.T) {
	bars := fakeBars(30, 3_600_000)
	const iv = int64(3_600_000)
	d := frvpDrawing(bars[5].T+iv/2, bars[20].T+iv/2)
	m := frvpSpanMapper(bars)
	i0, i1, ok := resolveFRVPSpan(m, d)
	if !ok || i0 != 6 || i1 != 20 {
		t.Fatalf("span [%d,%d] ok=%v, want [6,20]", i0, i1, ok)
	}
	o := fixedRangeOptions(d)
	p1 := computeVPVR(bars[i0:i1+1], o.rows, float64(o.vaPct))

	d.Pts[0].P, d.Pts[1].P = -1e6, 1e6
	i0b, i1b, ok := resolveFRVPSpan(m, d)
	if !ok || i0b != i0 || i1b != i1 {
		t.Fatalf("prices changed the span: [%d,%d] ok=%v", i0b, i1b, ok)
	}
	p2 := computeVPVR(bars[i0b:i1b+1], o.rows, float64(o.vaPct))
	if p1.POC != p2.POC || p1.VAH != p2.VAH || p1.TotalVol != p2.TotalVol {
		t.Fatalf("prices changed the profile: %+v vs %+v", p1, p2)
	}

	// The same times on a resampled series pick the same bars by identity,
	// but OHLCV reaggregation changes the profile.
	resampled := make([]market.Bar, len(bars[i0:i1+1]))
	copy(resampled, bars[i0:i1+1])
	for i := range resampled {
		resampled[i].V *= 3
	}
	m2 := frvpSpanMapper(resampled)
	a0, a1, ok := resolveFRVPSpan(m2, frvpDrawing(bars[i0].T, bars[i1].T))
	if !ok || a0 != 0 || a1 != len(resampled)-1 {
		t.Fatalf("resampled span [%d,%d] ok=%v", a0, a1, ok)
	}
	p3 := computeVPVR(resampled[a0:a1+1], o.rows, float64(o.vaPct))
	if math.Abs(p3.TotalVol-3*p1.TotalVol) > 1e-6 {
		t.Fatalf("resampled volume %v, want 3×%v", p3.TotalVol, p1.TotalVol)
	}
}

func TestFRVPOptionsJSON(t *testing.T) {
	d := &drawing{Kind: "vprange"}
	if o := fixedRangeOptions(d); o.rows != 24 || o.vaPct != 70 || o.widthPct != 30 || o.labels {
		t.Fatalf("defaults %+v", o)
	}
	d.FRVPRows, d.FRVPVAPct, d.FRVPWidth, d.FRVPLabels = 48, 80, 40, true
	if o := fixedRangeOptions(d); o.rows != 48 || o.vaPct != 80 || o.widthPct != 40 || !o.labels {
		t.Fatalf("overrides %+v", o)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var back drawing
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.FRVPRows != 48 || back.FRVPVAPct != 80 || back.FRVPWidth != 40 || !back.FRVPLabels {
		t.Fatalf("round trip lost options: %+v", back)
	}
	// Invalid values clamp or fall back; none can overflow a bin count.
	bad := &drawing{FRVPRows: -1, FRVPVAPct: 1000, FRVPWidth: 1000}
	if o := fixedRangeOptions(bad); o.rows != 24 || o.vaPct != 100 || o.widthPct != 100 {
		t.Fatalf("invalid options %+v", o)
	}
}

// The hit test uses the rows and levels that are actually painted: a click
// to the right of a short row, inside the old full-height box, is a miss.
func TestFRVPLayoutAndHit(t *testing.T) {
	a := testApp()
	newTester(a, true)
	bars := fakeBars(60, 3_600_000)
	m := frvpSpanMapper(bars)
	d := frvpDrawing(bars[10].T, bars[50].T)
	l, ok := a.layoutFixedRange(m, d)
	if !ok {
		t.Fatal("no layout")
	}
	if l.X < 0 || l.X+l.W > m.w+0.01 {
		t.Fatalf("layout x [%v,%v] outside plot width %v", l.X, l.X+l.W, m.w)
	}
	var target frvpRow
	found := false
	for _, r := range l.Rows {
		y := r.Y + r.H/2
		far := true
		for _, lv := range l.Levels {
			if math.Abs(float64(y-lv.Y)) <= float64(hitTolerance+2) {
				far = false
				break
			}
		}
		if far && r.W > 2 && r.W+15 < l.W && r.H > 4 {
			target, found = r, true
			break
		}
	}
	if !found {
		t.Fatal("no narrow row away from the levels to test")
	}
	y := target.Y + target.H/2
	if !hitFixedRange(l, l.X+target.W/2, y) {
		t.Fatal("a click on a painted row missed")
	}
	if hitFixedRange(l, l.X+target.W+10, y) {
		t.Fatal("a click in empty space beside a short row hit")
	}
	// Changing the anchors' prices still cannot change the painted profile.
	d.Pts[0].P, d.Pts[1].P = 0, 1e6
	l2, ok := a.layoutFixedRange(m, d)
	if !ok || l2.prof.POC != l.prof.POC || l2.prof.TotalVol != l.prof.TotalVol {
		t.Fatalf("prices changed the painted profile: %+v vs %+v", l2.prof, l.prof)
	}
}

// A colour or width change must not recompute the numeric profile, while a
// rows/value-area or bar-history change must.
func TestFRVPCacheInvalidation(t *testing.T) {
	a := testApp()
	newTester(a, true)
	bars := fakeBars(40, 3_600_000)
	m := frvpSpanMapper(bars)
	d := frvpDrawing(bars[5].T, bars[30].T)
	if _, ok := a.layoutFixedRange(m, d); !ok {
		t.Fatal("no layout")
	}
	memo := func() *frvpMemo {
		s := a.renderState()
		v, ok := s.frvpProfiles[d.ID]
		if !ok {
			t.Fatal("no cached profile")
		}
		return &v
	}
	first := memo()
	if _, ok := a.layoutFixedRange(m, d); !ok {
		t.Fatal("no layout")
	}
	second := memo()
	if &first.profile.Bins[0] != &second.profile.Bins[0] {
		t.Fatal("an unchanged redraw recomputed the profile")
	}
	d.FRVPWidth = 40
	if _, ok := a.layoutFixedRange(m, d); !ok {
		t.Fatal("no layout")
	}
	if &memo().profile.Bins[0] != &first.profile.Bins[0] {
		t.Fatal("a width change recomputed the numeric profile")
	}
	d.FRVPRows = 48
	if _, ok := a.layoutFixedRange(m, d); !ok {
		t.Fatal("no layout")
	}
	if &memo().profile.Bins[0] == &first.profile.Bins[0] {
		t.Fatal("a rows change did not recompute the profile")
	}
}

// Dragging an endpoint past a pane separator keeps the drawing in its own
// pane and scale.
func TestFRVPDragKeepsPane(t *testing.T) {
	a := withIndicators("rsi")
	a.set.Magnet = false
	tt := newTester(a, true)
	a.pickTool("vprange")
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: 300, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: 400, Y: 320, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: 400, Y: 320, Button: 0})
	ds := drawings(a)
	if len(ds) != 1 || ds[0].Kind != "vprange" || ds[0].PaneID != "" {
		t.Fatalf("drawn: %+v", ds)
	}
	m := a.mapper()
	hx, hy := m.xy(ds[0].Pts[1])
	if d, h := a.drawingAt(hx, hy); d == nil || h != 1 {
		t.Fatalf("endpoint grip not hit: d=%v h=%d", d != nil, h)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: hx, Y: hy, Button: 0, Clicks: 1})
	if a.drag != dragDrawing || a.dragPaneID != "" {
		t.Fatalf("drag=%d pane=%q", a.drag, a.dragPaneID)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: hx, Y: a.plotH + 80, Button: 0})
	if a.dragPaneID != "" || drawings(a)[0].PaneID != "" {
		t.Fatalf("the drawing jumped panes: drag=%q drawing=%q", a.dragPaneID, drawings(a)[0].PaneID)
	}
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: hx, Y: a.plotH + 80, Button: 0})
}
