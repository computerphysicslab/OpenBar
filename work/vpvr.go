package main

import (
	"math"
	"sort"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

// Visible Range Volume Profile (VPVR): histograms volume across price levels
// within the bars currently in sight, marking the Point of Control (POC) and
// the Value Area (VAH–VAL) behind the candles.

// vpvrMaxRows is the shared ceiling for the VPVR indicator and the fixed
// range drawing: more rows than this cost more than they show on screen.
const vpvrMaxRows = 256

// vpvrBin is one price bucket of a volume profile.
type vpvrBin struct {
	Lo, Hi, Up, Down, Total float64
}

// vpvrProfile is the volume distribution across a range of bars.
type vpvrProfile struct {
	Bins                   []vpvrBin
	POCIdx, VAHIdx, VALIdx int
	POC, VAH, VAL          float64
	MaxVol, TotalVol       float64
}

// vpvrAnchor freezes a volume profile's range by time identity, not index.
// Both ends must still be present in the loaded series for it to apply.
type vpvrAnchor struct {
	FirstT, LastT  int64
	Symbol, Period string
}

// vpvrSettings are the VPVR indicator's inputs, with the latest two
// optional switches read as false when an older profile has no value.
type vpvrSettings struct {
	rows                 int
	vaPct, widthPct      float64
	showVA, dpoc, anchor bool
}

// vpvrGridFor is the price grid computeVPVR uses for a set of bars: the
// lowest low, the highest high and one row's height.
func vpvrGridFor(bars []market.Bar, rows int) (minL, maxH, step float64, ok bool) {
	if len(bars) == 0 || rows <= 0 {
		return 0, 0, 0, false
	}
	minL, maxH = bars[0].L, bars[0].H
	for _, b := range bars[1:] {
		minL, maxH = min(minL, b.L), max(maxH, b.H)
	}
	if minL >= maxH || math.IsNaN(minL) || math.IsNaN(maxH) {
		return 0, 0, 0, false
	}
	return minL, maxH, (maxH - minL) / float64(rows), true
}

// vpvrMakeBins lays rows out on that grid; the last row ends exactly at maxH.
func vpvrMakeBins(minL, maxH, step float64, rows int) []vpvrBin {
	bins := make([]vpvrBin, rows)
	bins[0].Lo = minL
	for i := range rows {
		if i > 0 {
			bins[i].Lo = bins[i-1].Hi
		}
		if i == rows-1 {
			bins[i].Hi = maxH
		} else {
			bins[i].Hi = minL + float64(i+1)*step
		}
	}
	return bins
}

// vpvrAddBar spreads one bar's volume across the bins its [L,H] covers, in
// proportion to the overlap. Shared with the developing POC so every prefix
// uses exactly the final profile's rules.
func vpvrAddBar(bins []vpvrBin, b market.Bar, minL, step float64) {
	rows := len(bins)
	if rows == 0 || b.V <= 0 || math.IsNaN(b.V) {
		return
	}
	up := b.C >= b.O
	if b.H <= b.L {
		idx := min(max(int(math.Floor((b.C-minL)/step)), 0), rows-1)
		if up {
			bins[idx].Up += b.V
		} else {
			bins[idx].Down += b.V
		}
		return
	}
	i0 := min(max(int(math.Floor((b.L-minL)/step)), 0), rows-1)
	i1 := min(max(int(math.Floor((b.H-minL)/step)), 0), rows-1)
	for i0 > 0 && b.L < bins[i0].Lo {
		i0--
	}
	for i0 < rows-1 && b.L >= bins[i0].Hi {
		i0++
	}
	for i1 < rows-1 && b.H > bins[i1].Hi {
		i1++
	}
	for i1 > i0 && b.H <= bins[i1].Lo {
		i1--
	}
	if i0 == i1 {
		if up {
			bins[i0].Up += b.V
		} else {
			bins[i0].Down += b.V
		}
		return
	}
	span := b.H - b.L
	for k := i0; k <= i1; k++ {
		lo, hi := max(b.L, bins[k].Lo), min(b.H, bins[k].Hi)
		if hi <= lo {
			continue
		}
		v := b.V * ((hi - lo) / span)
		if up {
			bins[k].Up += v
		} else {
			bins[k].Down += v
		}
	}
}

// vpvrTotals fills each bin's total and picks the POC, breaking ties toward
// the middle row exactly as before.
func vpvrTotals(bins []vpvrBin) (total, maxVol float64, pocIdx int, ok bool) {
	midIdx := float64(len(bins)-1) / 2
	for i := range bins {
		bins[i].Total = bins[i].Up + bins[i].Down
		total += bins[i].Total
		if bins[i].Total > maxVol || (bins[i].Total == maxVol && math.Abs(float64(i)-midIdx) < math.Abs(float64(pocIdx)-midIdx)) {
			maxVol, pocIdx = bins[i].Total, i
		}
	}
	return total, maxVol, pocIdx, total > 0
}

// computeVPVR divides [minL, maxH] of bars into rows equal price bins,
// allocates each bar's volume proportionally across the bins its [L, H] spans,
// finds the Point of Control (POC), and expands the Value Area around the POC
// until at least vaPct percent of total volume is covered.
func computeVPVR(bars []market.Bar, rows int, vaPct float64) vpvrProfile {
	if len(bars) == 0 || rows <= 0 {
		return vpvrProfile{}
	}
	vaPct = min(max(vaPct, 0), 100)
	minL, maxH, step, ok := vpvrGridFor(bars, rows)
	if !ok {
		return vpvrProfile{}
	}
	bins := vpvrMakeBins(minL, maxH, step, rows)
	for _, b := range bars {
		vpvrAddBar(bins, b, minL, step)
	}
	totalVol, maxVol, pocIdx, ok := vpvrTotals(bins)
	if !ok {
		return vpvrProfile{}
	}

	// Expand Value Area from POC by comparing adjacent 2-bin sums above and
	// below (falling back to 1 bin at the edges) until acc reaches target.
	lo, hi := pocIdx, pocIdx
	acc := bins[pocIdx].Total
	target := totalVol * vaPct / 100
	for acc < target && (lo > 0 || hi < rows-1) {
		var aboveVol, belowVol float64
		aboveCount, belowCount := 0, 0
		if hi+1 < rows {
			aboveVol += bins[hi+1].Total
			aboveCount++
			if hi+2 < rows {
				aboveVol += bins[hi+2].Total
				aboveCount++
			}
		}
		if lo-1 >= 0 {
			belowVol += bins[lo-1].Total
			belowCount++
			if lo-2 >= 0 {
				belowVol += bins[lo-2].Total
				belowCount++
			}
		}
		expandAbove := belowCount == 0 || (aboveCount > 0 && aboveVol >= belowVol)
		if expandAbove {
			for s := 0; s < aboveCount && acc < target; s++ {
				hi++
				acc += bins[hi].Total
			}
		} else {
			for s := 0; s < belowCount && acc < target; s++ {
				lo--
				acc += bins[lo].Total
			}
		}
	}

	return vpvrProfile{
		Bins:     bins,
		POCIdx:   pocIdx,
		VAHIdx:   hi,
		VALIdx:   lo,
		POC:      (bins[pocIdx].Lo + bins[pocIdx].Hi) / 2,
		VAH:      bins[hi].Hi,
		VAL:      bins[lo].Lo,
		MaxVol:   maxVol,
		TotalVol: totalVol,
	}
}

func vpvrParams(ind *indicator) vpvrSettings {
	s := vpvrSettings{rows: 24, vaPct: 70, widthPct: 30, showVA: true}
	if len(ind.Params) > 0 {
		s.rows = min(max(iparam(ind.Params, 0), 1), vpvrMaxRows)
	}
	if len(ind.Params) > 1 {
		s.vaPct = ind.Params[1]
	}
	if len(ind.Params) > 2 {
		s.widthPct = ind.Params[2]
	}
	if len(ind.Params) > 3 {
		s.showVA = ind.Params[3] != 0
	}
	if len(ind.Params) > 4 {
		s.dpoc = ind.Params[4] != 0
	}
	if len(ind.Params) > 5 {
		s.anchor = ind.Params[5] != 0
	}
	return s
}

// visibleSpan is the range of bars currently in sight on the active cell's plot.
func (a *application) visibleSpan() (from, to int, ok bool) {
	bars, _ := a.displayBars()
	n := len(bars)
	if n == 0 {
		return 0, -1, false
	}
	w := a.plotW
	if w <= 0 {
		w = a.bounds.W - axisW
	}
	if w <= 0 {
		return 0, n - 1, true
	}
	v := a.view
	a.clampView(&v, w, n)
	from, to = v.span(w, n)
	if to < from {
		return 0, -1, false
	}
	return from, to, true
}

const (
	// vpvrDPOCParam is the index of the "show developing POC" input.
	vpvrDPOCParam = 4
	// vpvrAnchorParam is the index of the "anchor to latest bar" input.
	vpvrAnchorParam = 5
)

// syncVPVRAnchor captures the frozen range when anchoring is switched on,
// and clears it when off. Editing rows, colours or DPOC never re-captures.
func (a *application) syncVPVRAnchor(ind *indicator) {
	if !vpvrParams(ind).anchor {
		ind.VPVRAnchor = nil
		return
	}
	if ind.VPVRAnchor != nil {
		return
	}
	if bars, _ := a.displayBars(); len(bars) > 0 {
		if from, to, ok := a.visibleSpan(); ok {
			ind.VPVRAnchor = vpvrCaptureAnchor(bars, to-from+1, a.symbol, a.interval)
		}
	}
}

// vpvrStatus says why a profile used the range it did; the legend shows it.
type vpvrStatus int

const (
	vpvrVisible     vpvrStatus = iota // the range in sight
	vpvrAnchored                      // the frozen range is available
	vpvrWaiting                       // anchoring is on, but nothing was captured yet
	vpvrOtherSeries                   // the anchor belongs to another symbol or period
	vpvrMissing                       // one of the frozen ends is not in the series
)

// vpvrCaptureAnchor freezes the newest visibleCount bars of the loaded
// series, by their timestamps. It captures nothing without bars.
func vpvrCaptureAnchor(bars []market.Bar, visibleCount int, symbol, period string) *vpvrAnchor {
	if len(bars) == 0 {
		return nil
	}
	if visibleCount < 1 {
		visibleCount = 1
	}
	visibleCount = min(visibleCount, len(bars))
	return &vpvrAnchor{
		FirstT: bars[len(bars)-visibleCount].T, LastT: bars[len(bars)-1].T,
		Symbol: symbol, Period: period,
	}
}

// vpvrSpan resolves the range an indicator actually profiles. Anchored ends
// are found by timestamp: a missing end is reported, never clamped or quietly
// replaced by the visible range.
func vpvrSpan(ind *indicator, bars []market.Bar, from, to int, symbol, period string) (lo, hi int, status vpvrStatus) {
	lo, hi = from, to
	if !vpvrParams(ind).anchor {
		return lo, hi, vpvrVisible
	}
	an := ind.VPVRAnchor
	if an == nil {
		return lo, hi, vpvrWaiting
	}
	if an.Symbol != symbol || an.Period != period {
		return lo, hi, vpvrOtherSeries
	}
	lo = sort.Search(len(bars), func(i int) bool { return bars[i].T >= an.FirstT })
	hi = sort.Search(len(bars), func(i int) bool { return bars[i].T > an.LastT }) - 1
	if lo >= len(bars) || hi < 0 || hi < lo || bars[lo].T != an.FirstT || bars[hi].T != an.LastT {
		return lo, hi, vpvrMissing
	}
	return lo, hi, vpvrAnchored
}

// vpvrStatusText is the legend's short note when a profile is anchored.
func vpvrStatusText(status vpvrStatus) string {
	switch status {
	case vpvrAnchored:
		return lang.T("已锚定")
	case vpvrWaiting:
		return lang.T("等待锚定")
	case vpvrOtherSeries:
		return lang.T("锚定于其他品种或周期")
	case vpvrMissing:
		return lang.T("锚定范围不可用")
	}
	return ""
}

// dpocAccum is the incremental state of a developing-POC curve. Prefixes
// use the same grid and volume rules as computeVPVR, so the last point is
// exactly the POC of the final profile. A grid that grows with a new high or
// low re-bins all bars seen so far; otherwise only the new bar is added.
type dpocAccum struct {
	bins             []vpvrBin
	minL, maxH, step float64
	have             bool
	n                int
	points           []float64
	check            uint64
}

// barsChecksum is a cheap content fingerprint of a prefix. It lets a cached
// accumulator be kept across a tick or an append, but rebuilt on any change
// inside what it already consumed.
func barsChecksum(bars []market.Bar) uint64 {
	var h uint64 = 1469598103934665603
	for _, b := range bars {
		for _, v := range []float64{float64(b.T), b.O, b.H, b.L, b.C, b.V} {
			h ^= math.Float64bits(v)
			h *= 1099511628211
		}
	}
	return h
}

func (d *dpocAccum) grow(bars []market.Bar, rows int) {
	if rows <= 0 {
		return
	}
	if cap(d.points) < len(bars) {
		old := d.points
		d.points = make([]float64, len(bars))
		copy(d.points, old[:d.n])
	}
	for ; d.n < len(bars); d.n++ {
		b := bars[d.n]
		gMin, gMax, gStep, ok := vpvrGridFor(bars[:d.n+1], rows)
		if !ok {
			d.points[d.n] = nan
			continue
		}
		if !d.have || gMin != d.minL || gMax != d.maxH {
			d.minL, d.maxH, d.step = gMin, gMax, gStep
			d.bins = vpvrMakeBins(d.minL, d.maxH, d.step, rows)
			for j := 0; j <= d.n; j++ {
				vpvrAddBar(d.bins, bars[j], d.minL, d.step)
			}
			d.have = true
		} else {
			vpvrAddBar(d.bins, b, d.minL, d.step)
		}
		_, _, poc, ok := vpvrTotals(d.bins)
		if ok {
			d.points[d.n] = (d.bins[poc].Lo + d.bins[poc].Hi) / 2
		} else {
			d.points[d.n] = nan
		}
	}
	d.check = barsChecksum(bars)
	if len(d.points) > len(bars) {
		d.points = d.points[:len(bars)]
	}
}

func computeDevelopingPOC(bars []market.Bar, rows int) []float64 {
	var d dpocAccum
	d.grow(bars, rows)
	out := make([]float64, len(bars))
	copy(out, d.points)
	return out
}

type dpocKey struct {
	lo, hi, rows int
	firstT       int64
	anchor       vpvrAnchor
}

type dpocMemo struct {
	key dpocKey
	acc dpocAccum
}

type vpvrKey struct {
	bars                barStamp
	gen, from, to, rows int
	vaPct               float64
	anchor              vpvrAnchor
}

type vpvrMemo struct {
	key     vpvrKey
	profile vpvrProfile
}

// vpvrDPOC returns the developing-POC curve of bars[lo:hi+1], reusing the
// cached accumulator when the already-seen prefix is unchanged. A tick on
// the newest bar or an append only grows it; an interior edit rebuilds it.
func (a *application) vpvrDPOC(ind *indicator, bars []market.Bar, lo, hi int) []float64 {
	st := vpvrParams(ind)
	if !st.dpoc || lo < 0 || hi < lo || hi >= len(bars) {
		return nil
	}
	var an vpvrAnchor
	if ind.VPVRAnchor != nil {
		an = *ind.VPVRAnchor
	}
	key := dpocKey{lo: lo, hi: hi, rows: st.rows, firstT: bars[lo].T, anchor: an}
	state := a.renderState()
	if saved, ok := state.dpoc[ind.ID]; ok && saved.key.lo == lo && saved.key.rows == st.rows &&
		saved.key.firstT == key.firstT && saved.key.anchor == an && saved.acc.n <= hi-lo+1 &&
		saved.acc.check == barsChecksum(bars[lo:lo+saved.acc.n]) {
		saved.acc.grow(bars[lo:hi+1], st.rows)
		saved.key = key
		return saved.acc.points
	}
	var acc dpocAccum
	acc.grow(bars[lo:hi+1], st.rows)
	if state.dpoc == nil || len(state.dpoc) > len(a.indicators) {
		state.dpoc = make(map[int64]dpocMemo)
	}
	state.dpoc[ind.ID] = dpocMemo{key, acc}
	return acc.points
}

func (a *application) vpvrProfile(ind *indicator, from, to int) vpvrProfile {
	bars, _ := a.displayBars()
	if from < 0 || to < from || to >= len(bars) {
		return vpvrProfile{}
	}
	st := vpvrParams(ind)
	rows, vaPct := st.rows, st.vaPct
	state := a.renderState()
	var an vpvrAnchor
	if ind.VPVRAnchor != nil {
		an = *ind.VPVRAnchor
	}
	key := vpvrKey{a.barStamp(bars), a.gen, from, to, rows, vaPct, an}
	if saved, ok := state.profiles[ind.ID]; ok && saved.key == key {
		return saved.profile
	}
	profile := computeVPVR(bars[from:to+1], rows, vaPct)
	if state.profiles == nil || len(state.profiles) > len(a.indicators) {
		state.profiles = make(map[int64]vpvrMemo)
	}
	state.profiles[ind.ID] = vpvrMemo{key, profile}
	return profile
}

// drawVPVR draws every visible VPVR indicator behind the candles, over the
// whole plot, its bars standing on its right edge.
func (a *application) drawVPVR(p *ui.Painter, plot ui.Rect, bars []market.Bar, from, to int, x func(int) float32, y func(float64) float32, px float32, mid, snap func(float32) float32) {
	if from < 0 || to < from || to >= len(bars) {
		return
	}
	for i := range a.indicators {
		ind := &a.indicators[i]
		if !a.indShown(ind) || ind.Kind != "vpvr" {
			continue
		}
		k, ok := kindOf(ind.Kind)
		if !ok {
			continue
		}
		st := vpvrParams(ind)
		if st.anchor && ind.VPVRAnchor == nil {
			a.syncVPVRAnchor(ind) // a profile restored with no bars captures on first draw
		}
		lo, hi, status := vpvrSpan(ind, bars, from, to, a.symbol, a.interval)
		if status != vpvrVisible && status != vpvrAnchored || hi < lo || hi >= len(bars) {
			continue
		}
		// The Style tab's plot switches are authoritative: VPVR has its own
		// renderer, so it must honour PlotOff like the series-based kinds do.
		hidePOC := ind.plotHidden(k, 1)
		showVA := st.showVA && !ind.plotHidden(k, 2)
		paintProfile(p, a.vpvrProfile(ind, lo, hi), plot, y, px, mid, snap, profileLook{
			up: ind.color(k, 0), down: ind.downColor(k, 0), poc: ind.color(k, 1), va: ind.color(k, 2),
			pocW: max(ind.width(1), float32(1.5)), vaW: ind.width(2), widthPct: st.widthPct, showVA: showVA, hidePOC: hidePOC, right: true,
		})
		// The developing-POC curve has its own input; the Style tab's POC
		// switch hides the profile's level, not this trajectory.
		if st.dpoc {
			points := a.vpvrDPOC(ind, bars, lo, hi)
			if len(points) > 0 {
				p.Clip(plot, 0, func() {
					drawDevelopingPOC(p, x, y, lo, points, ind.color(k, 1), max(ind.width(1), float32(1)), lineSolid)
				})
			}
		}
	}
}

// drawDevelopingPOC is the POC of each successive prefix, as a line over the
// candles in the same price scale. It cuts at NaN and never adds a second
// price tag: its last point is the profile's POC by construction.
func drawDevelopingPOC(p *ui.Painter, x func(int) float32, y func(float64) float32, lo int, points []float64, col mygostyle.Color, w float32, style int) {
	var lastX, lastY float32
	started := false
	for i, v := range points {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			started = false
			continue
		}
		x0, y0 := x(lo+i), y(v)
		if started {
			strokeLine(p, lastX, lastY, x0, y0, w, col, style)
		}
		lastX, lastY, started = x0, y0, true
	}
}

// profileLook is how paintProfile paints a volume profile: its colors and
// widths, how wide its longest bar is in percent of its area, whether it
// marks the Value Area, and whether its bars stand on the area's right edge
// or its left.
type profileLook struct {
	up, down, poc, va mygostyle.Color
	pocW, vaW         float32
	widthPct          float64
	showVA, right     bool
	pocStyle          int  // the POC line's: lineSolid, lineDashed, lineDotted
	hidePOC           bool // false keeps the POC line, as every other caller expects
}

// paintProfile paints prof across area: the Value Area band, the stacked
// Up/Down volume bars, the VAH/VAL dashed lines and the POC line.
func paintProfile(p *ui.Painter, prof vpvrProfile, area ui.Rect, y func(float64) float32, px float32, mid, snap func(float32) float32, look profileLook) {
	if len(prof.Bins) == 0 || prof.MaxVol <= 0 || area.W <= 0 {
		return
	}
	left, right := area.X, area.X+area.W
	if look.showVA {
		yVAH, yVAL := y(prof.VAH), y(prof.VAL)
		bandTop := max(min(yVAH, yVAL), area.Y)
		bandBot := min(max(yVAH, yVAL), area.Y+area.H)
		if bandBot > bandTop {
			p.Fill(ui.Rect{X: left, Y: bandTop, W: area.W, H: bandBot - bandTop}, look.va.Alpha(0.05), 0)
		}
	}

	maxBarW := area.W * float32(look.widthPct/100)
	for idx, bin := range prof.Bins {
		if bin.Total <= 0 {
			continue
		}
		yTop := snap(y(bin.Hi))
		yBot := snap(y(bin.Lo))
		if yBot < area.Y || yTop > area.Y+area.H || yBot <= yTop {
			continue
		}
		rawH := yBot - yTop
		gap := float32(0)
		if rawH > 3 {
			gap = 1
		}
		barH := max(rawH-gap, px)

		alpha := float32(0.45)
		if look.showVA {
			if idx >= prof.VALIdx && idx <= prof.VAHIdx {
				alpha = 0.55
			} else {
				alpha = 0.22
			}
		}

		totalW := max(maxBarW*float32(bin.Total/prof.MaxVol), px)
		upW := totalW * float32(bin.Up/bin.Total)
		// Down then Up from the edge the bars stand on: Up nearest it.
		edge, out := right, float32(-1)
		if !look.right {
			edge, out = left, 1
		}
		xFar := snap(edge + out*totalW)
		xMid := snap(edge + out*upW)
		if bin.Down > 0 && xMid != xFar {
			p.Fill(ui.Rect{X: min(xMid, xFar), Y: yTop, W: max(xMid, xFar) - min(xMid, xFar), H: barH}, look.down.Alpha(alpha), 0)
		}
		if bin.Up > 0 && xMid != edge {
			p.Fill(ui.Rect{X: min(xMid, edge), Y: yTop, W: max(xMid, edge) - min(xMid, edge), H: barH}, look.up.Alpha(alpha), 0)
		}
	}

	if look.showVA {
		for _, lvl := range []float64{prof.VAH, prof.VAL} {
			if yy := mid(y(lvl)); yy >= area.Y && yy <= area.Y+area.H {
				dash(p, left, yy, right, yy, look.vaW, look.va.Alpha(0.85), "")
			}
		}
	}
	if !look.hidePOC {
		if yPOC := mid(y(prof.POC)); yPOC >= area.Y && yPOC <= area.Y+area.H {
			if look.pocStyle == lineSolid {
				p.Line(left, yPOC, right, yPOC, look.pocW, look.poc)
			} else {
				strokeLine(p, left, yPOC, right, yPOC, look.pocW, look.poc, look.pocStyle)
			}
		}
	}
}

// A fixed range volume profile is a drawing (#114): VPVR's profile of the
// bars between its two points' times, its bars standing on the range's
// left edge, its POC in the drawing's color and line.
const (
	frvpRows      = 24
	frvpValueArea = 70
	frvpWidth     = 30
)

// frvpOptions are the resolved settings of one drawing. Zero fields in the
// saved drawing mean the defaults, so old files keep their profile.
type frvpOptions struct {
	rows     int
	vaPct    int
	widthPct int
	labels   bool
	dpoc     bool
}

func fixedRangeOptions(d *drawing) frvpOptions {
	o := frvpOptions{rows: frvpRows, vaPct: frvpValueArea, widthPct: frvpWidth, labels: d.FRVPLabels, dpoc: d.FRVPDPOC}
	if d.FRVPRows >= 1 {
		o.rows = min(d.FRVPRows, vpvrMaxRows)
	}
	if d.FRVPVAPct >= 1 {
		o.vaPct = min(d.FRVPVAPct, 100)
	}
	if d.FRVPWidth >= 1 {
		o.widthPct = min(d.FRVPWidth, 100)
	}
	return o
}

// resolveFRVPSpan is the inclusive bar span of d's two time anchors. It is
// clipped to the loaded series, not the viewport, and anchors wholly outside
// the series produce no profile instead of a spurious one-bar edge.
func resolveFRVPSpan(m mapper, d *drawing) (i0, i1 int, ok bool) {
	if len(d.Pts) < 2 || len(m.bars) == 0 {
		return 0, 0, false
	}
	lo, hi := min(d.Pts[0].T, d.Pts[1].T), max(d.Pts[0].T, d.Pts[1].T)
	first, last := m.bars[0].T, m.bars[len(m.bars)-1].T
	if hi < first || lo > last {
		return 0, 0, false
	}
	lo, hi = max(lo, first), min(hi, last)
	i0 = max(int(math.Ceil(m.idx(lo)-1e-9)), 0)
	i1 = min(int(math.Floor(m.idx(hi)+1e-9)), len(m.bars)-1)
	return i0, i1, i1 >= i0
}

// frvpRow is one painted row, in plot-local coordinates: its top, height and
// the width its bar actually reaches from the profile's left edge.
type frvpRow struct {
	Y, H, W float32
}

// frvpLevel is a level actually painted, with the price it represents.
type frvpLevel struct {
	Kind  string
	Y     float32
	Price float64
}

// frvpPoint is one developing-POC vertex: a bar index in the series and
// the price it represents, kept in prices so the pane's own Y scale maps it.
type frvpPoint struct {
	Bar   int
	Price float64
}

// frvpLayout is the geometry shared by painting and hit-testing, so a click
// selects the profile only on the rows and levels that are really drawn.
type frvpLayout struct {
	prof   vpvrProfile
	opts   frvpOptions
	X, W   float32
	Rows   []frvpRow
	Levels []frvpLevel
	DPOC   []frvpPoint
}

type frvpCacheKey struct {
	stamp       barStamp
	gen, i0, i1 int
	rows, vaPct int
}

type frvpMemo struct {
	key     frvpCacheKey
	profile vpvrProfile
	dpoc    []float64 // prices, indexed by the resolved span's bars
}

// frvpProfile caches the numeric profile, not the pixels: panning, zooming,
// recolouring or re-sizing a drawing must not recompute it, while a change of
// bar volume (same timestamps) must.
func (a *application) frvpProfile(m mapper, d *drawing, o frvpOptions, i0, i1 int) vpvrProfile {
	key := frvpCacheKey{a.barStamp(m.bars), a.gen, i0, i1, o.rows, o.vaPct}
	state := a.renderState()
	if saved, ok := state.frvpProfiles[d.ID]; ok && saved.key == key {
		return saved.profile
	}
	prof := computeVPVR(m.bars[i0:i1+1], o.rows, float64(o.vaPct))
	if state.frvpProfiles == nil || len(state.frvpProfiles) > 64 {
		state.frvpProfiles = make(map[int64]frvpMemo)
	}
	state.frvpProfiles[d.ID] = frvpMemo{key: key, profile: prof}
	return prof
}

// frvpDPOC is the cumulative POC of the drawing's resolved span. It is kept
// in prices with the profile, so turning the switch on later (or a change of
// volume in the last bar) recomputes it without mixing in other drawings.
func (a *application) frvpDPOC(m mapper, d *drawing, o frvpOptions, i0, i1 int) []float64 {
	if !o.dpoc {
		return nil
	}
	a.frvpProfile(m, d, o, i0, i1) // ensures the memo exists and is current
	state := a.renderState()
	saved, ok := state.frvpProfiles[d.ID]
	if !ok {
		return nil
	}
	if len(saved.dpoc) == i1-i0+1 {
		return saved.dpoc
	}
	points := computeDevelopingPOC(m.bars[i0:i1+1], o.rows)
	saved.dpoc = points
	state.frvpProfiles[d.ID] = saved
	return points
}

// layoutFixedRange resolves the span, the profile and the painted geometry
// in one place. All coordinates are plot-local; painting adds plot.X/plot.Y.
func (a *application) layoutFixedRange(m mapper, d *drawing) (frvpLayout, bool) {
	i0, i1, ok := resolveFRVPSpan(m, d)
	if !ok {
		return frvpLayout{}, false
	}
	o := fixedRangeOptions(d)
	prof := a.frvpProfile(m, d, o, i0, i1)
	if len(prof.Bins) == 0 || prof.MaxVol <= 0 {
		return frvpLayout{}, false
	}
	half := m.v.spacing / 2
	x0, x1 := max(m.x(m.bars[i0].T)-half, 0), min(m.x(m.bars[i1].T)+half, m.w)
	if x1 <= x0 {
		return frvpLayout{}, false
	}
	l := frvpLayout{prof: prof, opts: o, X: x0, W: x1 - x0}
	maxBarW := l.W * float32(o.widthPct) / 100
	for _, bin := range prof.Bins {
		if bin.Total <= 0 {
			continue
		}
		yTop, yBot := max(m.y(bin.Hi), 0), min(m.y(bin.Lo), m.h)
		if yBot <= yTop {
			continue
		}
		l.Rows = append(l.Rows, frvpRow{Y: yTop, H: yBot - yTop, W: min(max(maxBarW*float32(bin.Total/prof.MaxVol), 1), l.W)})
	}
	for _, lv := range []struct {
		kind  string
		price float64
	}{{"VAH", prof.VAH}, {"VAL", prof.VAL}, {"POC", prof.POC}} {
		if y := m.y(lv.price); y >= 0 && y <= m.h {
			l.Levels = append(l.Levels, frvpLevel{Kind: lv.kind, Y: y, Price: lv.price})
		}
	}
	if o.dpoc {
		for i, price := range a.frvpDPOC(m, d, o, i0, i1) {
			if !math.IsNaN(price) && !math.IsInf(price, 0) {
				l.DPOC = append(l.DPOC, frvpPoint{Bar: i0 + i, Price: price})
			}
		}
	}
	return l, true
}

// hitFixedRange tests the same rows and levels paintProfile draws, with the
// usual grip tolerance; empty space beside a short row is not a hit.
func hitFixedRange(l frvpLayout, x, y float32) bool {
	for _, lv := range l.Levels {
		if distSeg(x, y, l.X, lv.Y, l.X+l.W, lv.Y) <= hitTolerance {
			return true
		}
	}
	for _, r := range l.Rows {
		if x >= l.X-hitTolerance && x <= l.X+r.W+hitTolerance && y >= r.Y-hitTolerance && y <= r.Y+r.H+hitTolerance {
			return true
		}
	}
	return false
}

// drawFixedRange paints d's profile over its range of bars.
func (a *application) drawFixedRange(p *ui.Painter, plot ui.Rect, m mapper, k palette, d *drawing) {
	l, ok := a.layoutFixedRange(m, d)
	if !ok {
		return
	}
	s := p.Scale()
	area := ui.Rect{X: plot.X + l.X, Y: plot.Y, W: l.W, H: plot.H}
	y := func(price float64) float32 { return plot.Y + m.y(price) }
	mid := func(v float32) float32 { return midPixel(v, s) }
	snap := func(v float32) float32 { return float32(math.Round(float64(v*s))) / s }
	levels := d.FRVPLabels
	paintProfile(p, l.prof, area, y, 1/s, mid, snap, profileLook{
		up: mygostyle.Hex(barUp), down: mygostyle.Hex(barDown), poc: drawColor(d, k), va: mygostyle.Hex("#2962ff"),
		pocW: lineWidth(d), vaW: 1, widthPct: float64(l.opts.widthPct), showVA: levels, hidePOC: !levels, pocStyle: d.Style,
	})
	if len(l.DPOC) > 0 {
		p.Clip(plot, 0, func() {
			drawFRVPDPOC(p, plot, m, l.DPOC, drawColor(d, k), max(lineWidth(d), float32(1)))
		})
	}
	if !l.opts.labels {
		return
	}
	ink := drawColor(d, k)
	for _, lv := range l.Levels {
		label(p, area.X+area.W+4, area.Y+lv.Y, span(lv.Kind, float32(a.set.Chart.TextSize), ink, 600), alignStart)
	}
}

// openVPVRInputsFromDrawing is the drawing settings' shortcut to the real
// anchor: reuse the chart's VPVR indicator, or add one, then open its Inputs
// where the follow-latest-bar switch lives. The drawing itself is untouched.
func (a *application) openVPVRInputsFromDrawing() {
	k, ok := kindOf("vpvr")
	if !ok {
		return
	}
	id := int64(0)
	for i := range a.indicators {
		if a.indicators[i].Kind == "vpvr" {
			id = a.indicators[i].ID
			break
		}
	}
	if id == 0 {
		a.addIndicator(k)
		for i := range a.indicators {
			if a.indicators[i].Kind == "vpvr" {
				id = a.indicators[i].ID
				break
			}
		}
	}
	if id == 0 {
		return
	}
	a.closeDrawing(true)
	a.openIndicator(id)
	a.indTab = 0 // 输入, after openIndicator's initialisation
}

// drawFRVPDPOC is a visual layer only: the cumulative POC of each bar in the
// drawing's span, projected with the same local mapper as the profile. The
// accumulation starts at the first anchored bar, not at the viewport's edge;
// clipping only hides pixels. Hit-testing is unchanged.
func drawFRVPDPOC(p *ui.Painter, plot ui.Rect, m mapper, points []frvpPoint, col mygostyle.Color, w float32) {
	var lastX, lastY float32
	started := false
	for _, pt := range points {
		if pt.Bar < 0 || pt.Bar >= len(m.bars) {
			continue
		}
		x0, y0 := plot.X+m.x(m.bars[pt.Bar].T), plot.Y+m.y(pt.Price)
		if started {
			strokeLine(p, lastX, lastY, x0, y0, w, col, lineSolid)
		}
		lastX, lastY, started = x0, y0, true
	}
}
