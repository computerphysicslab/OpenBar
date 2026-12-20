package main

import (
	"encoding/json"
	"image"
	"image/draw"
	"path/filepath"
	"strings"
	"testing"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// vpvrInkAt reports whether a colour is painted along the horizontal price
// level, in the plot's own coordinates.
func vpvrInkAt(a *application, tt *ui.Tester, price float64, want mygostyle.Color) bool {
	m := a.mapper()
	y := m.y(price)
	img := tt.Image()
	for x := float32(20); x < m.w-20; x += 6 {
		wx, wy := win(a, x, y)
		for dy := -1; dy <= 1; dy++ {
			if near8(img.RGBAAt(int(wx), int(wy)+dy), want, 45) {
				return true
			}
		}
	}
	return false
}

func vpvrStyleApp(t *testing.T) (*application, *ui.Tester, *indicator) {
	t.Helper()
	a := withIndicators("vpvr")
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	ind := &a.indicators[0]
	from, to, ok := a.visibleSpan()
	if !ok {
		t.Fatal("no visible span")
	}
	prof := a.vpvrProfile(ind, from, to)
	if len(prof.Bins) == 0 {
		t.Fatal("no profile")
	}
	return a, tt, ind
}

// The Style tab's POC switch really hides the orange POC line; the
// histogram and the value area are untouched.
func TestVPVRPOCStyleVisibility(t *testing.T) {
	a, tt, ind := vpvrStyleApp(t)
	from, to, _ := a.visibleSpan()
	prof := a.vpvrProfile(ind, from, to)
	orange := mygostyle.Color(hx("#ff9800"))
	if !vpvrInkAt(a, tt, prof.POC, orange) {
		t.Fatal("POC line missing with the plot visible")
	}
	ind.setPlotHidden(3, 1, true)
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	if vpvrInkAt(a, tt, prof.POC, orange) {
		t.Fatal("POC line still painted after hiding the plot")
	}
	ind.setPlotHidden(3, 1, false)
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	if !vpvrInkAt(a, tt, prof.POC, orange) {
		t.Fatal("POC line did not return after re-enabling the plot")
	}
}

// A copy of the painted frame, to compare before/after a visibility switch.
func vpvrFrame(tt *ui.Tester) *image.RGBA {
	src := tt.Image()
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, src.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

func vpvrFramesDiffer(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return true
	}
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if p != q {
				return true
			}
		}
	}
	return false
}

// Value area needs both the input and the Style plot switch; POC is
// independent of it. The whole frame is compared because the VA shading
// is translucent and its lines are dashed.
func TestVPVRValueAreaStyleVisibility(t *testing.T) {
	a, tt, ind := vpvrStyleApp(t)
	vpvrFrame(tt) // settle the first frame
	before := vpvrFrame(tt)
	ind.setPlotHidden(3, 2, true)
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	hidden := vpvrFrame(tt)
	if !vpvrFramesDiffer(before, hidden) {
		t.Fatal("hiding the value-area plot changed nothing on screen")
	}
	ind.setPlotHidden(3, 2, false)
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	if vpvrFramesDiffer(before, vpvrFrame(tt)) {
		t.Fatal("re-enabling the plot did not restore the frame")
	}
}

// The input alone hides the value area, without touching PlotOff.
func TestVPVRValueAreaInputVisibility(t *testing.T) {
	a, tt, ind := vpvrStyleApp(t)
	before := vpvrFrame(tt)
	ind.Params[3] = 0
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	if !vpvrFramesDiffer(before, vpvrFrame(tt)) {
		t.Fatal("the value-area input did not affect the frame")
	}
}

// The legend must not read out a POC that the chart does not draw, while
// the value area can stay when its own input is on.
func TestVPVRLegendVisibility(t *testing.T) {
	a, tt, ind := vpvrStyleApp(t)
	ind.setPlotHidden(3, 1, true)
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	joined := strings.Join(tt.Texts(), " ")
	if strings.Contains(joined, "POC") {
		t.Fatalf("legend shows POC with the plot hidden: %s", joined)
	}
	if !strings.Contains(joined, "VAH") || !strings.Contains(joined, "VAL") {
		t.Fatalf("legend lost value area when only POC was hidden: %s", joined)
	}
}

// Loading a profile with a short or absent PlotOff must not panic, and a
// saved PlotOff[1] still hides the POC.
func TestVPVRLegacyPlotOff(t *testing.T) {
	var ind indicator
	if err := json.Unmarshal([]byte(`{"ID":1,"Kind":"vpvr","Params":[24,70,30,1]}`), &ind); err != nil {
		t.Fatal(err)
	}
	kind := kindOfMust(t, "vpvr")
	if ind.plotHidden(kind, 1) {
		t.Fatal("a missing PlotOff hid the POC")
	}
	ind.setPlotHidden(3, 1, true)
	if !ind.plotHidden(kind, 1) {
		t.Fatal("PlotOff[1] was not saved")
	}
}

// The reported profile: DPOC on, POC plot hidden. The curve must still be
// painted; only POC's own level and tag stay hidden.
func TestVPVRDPOCIndependentOfPOCPlot(t *testing.T) {
	a, tt, ind := vpvrStyleApp(t)
	ind.Params[3], ind.Params[4], ind.Params[5] = 0, 1, 0
	ind.setPlotHidden(3, 1, true) // exactly the user's saved state
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	withCurve := vpvrFrame(tt)
	if len(withCurve.Pix) == 0 {
		t.Fatal("no frame")
	}
	ind.Params[4] = 0
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	if !vpvrFramesDiffer(withCurve, vpvrFrame(tt)) {
		t.Fatal("turning DPOC off changed nothing: the curve was not drawn")
	}
	// The legend still reads out DPOC, but not the POC level.
	ind.Params[4] = 1
	a.cell.repaintData()
	tt.Frame()
	tt.Frame()
	joined := strings.Join(tt.Texts(), " ")
	if !strings.Contains(joined, "DPOC") {
		t.Fatalf("legend lost the DPOC entry: %s", joined)
	}
	for _, s := range tt.Texts() {
		if strings.HasPrefix(strings.TrimSpace(s), "POC") {
			t.Fatalf("legend still shows the hidden POC level: %q", s)
		}
	}
}
