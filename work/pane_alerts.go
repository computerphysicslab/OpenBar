package main

import (
	"math"
	"strconv"
)

// paneAlert is an active numeric indicator alert resolved to one pane and
// plot. It is derived from a.set.Alerts on demand; there is no parallel
// drawing object to keep in sync.
type paneAlert struct {
	ID    int64
	IndID int64
	Item  int
	Value float64
}

// paneAlertLevels resolves a.set.Alerts that belong to ind. A saved IndID
// pins an alert to its instance even when an identical indicator sits in
// another pane; a legacy alert without one resolves only when exactly one
// matching instance exists, so ambiguity is never guessed.
func (a *application) paneAlertLevels(ind *indicator) []paneAlert {
	if ind == nil || a.symbol == "" {
		return nil
	}
	kind, ok := kindOf(ind.Kind)
	if !ok || kind.broken != "" {
		return nil
	}
	params := encodeIndParams(ind.Params)
	matches := 0
	for i := range a.indicators {
		c := &a.indicators[i]
		if c.Kind == ind.Kind && encodeIndParams(c.Params) == params && c.Source == ind.Source {
			matches++
		}
	}
	var out []paneAlert
	for j := range a.set.Alerts {
		al := &a.set.Alerts[j]
		if !al.Active || al.IndKind != ind.Kind || al.IndParams != params || al.IndSource != ind.Source {
			continue
		}
		if al.Symbol != a.symbol || (al.Interval != "" && al.Interval != a.interval) {
			continue
		}
		if al.Cond == "cond" || al.Cond == "call" || math.IsNaN(al.Price) || math.IsInf(al.Price, 0) {
			continue
		}
		if al.IndItem < 0 || al.IndItem >= len(kind.plots) {
			continue
		}
		if al.IndID != 0 {
			if al.IndID != ind.ID {
				continue
			}
		} else if matches != 1 {
			continue
		}
		out = append(out, paneAlert{ID: al.ID, IndID: ind.ID, Item: al.IndItem, Value: al.Price})
	}
	return out
}

// visiblePaneAlertLevels are the resolved alerts whose plot shows in ind's
// pane. A drag uses its provisional value for the line being moved.
func (a *application) visiblePaneAlertLevels(ind *indicator, kind *indKind) []paneAlert {
	out := a.paneAlertLevels(ind)
	kept := out[:0]
	for _, pa := range out {
		if ind.plotHidden(kind, pa.Item) {
			continue
		}
		if a.drag == dragAlert && a.alertDragInd == ind.ID && pa.ID == a.alertDragID {
			pa.Value = a.alertDragVal
		}
		kept = append(kept, pa)
	}
	return kept
}

// hitPaneAlert is the closest active pane alert line within hitTolerance of
// the pointer's pane-local y.
func (a *application) hitPaneAlert(ind *indicator, y float32) paneAlert {
	kind, ok := kindOf(ind.Kind)
	if !ok {
		return paneAlert{}
	}
	var best paneAlert
	bestD := float32(hitTolerance) + 1
	m, _, ok := a.mapperForPane(strconv.FormatInt(ind.ID, 10))
	if !ok {
		return paneAlert{}
	}
	for _, pa := range a.visiblePaneAlertLevels(ind, kind) {
		d := float32(math.Abs(float64(m.y(pa.Value) - y)))
		if d < bestD {
			bestD, best = d, pa
		}
	}
	if bestD > hitTolerance {
		return paneAlert{}
	}
	return best
}

// paneAlertValue inverts the pane's scale and, with the magnet on, snaps to
// the indicator's own values at the bar under x — never to OHLC prices.
func (a *application) paneAlertValue(ind *indicator, m mapper, x, y float32, mg magnet) float64 {
	v := m.sc.at(y, m.ax)
	kind, _ := kindOf(ind.Kind)
	prec := ind.precision(kind)
	if prec >= 0 {
		pow := math.Pow10(prec)
		v = math.Round(v*pow) / pow
	}
	if mg.strength == magnetOff || len(m.bars) == 0 {
		return v
	}
	i := int(math.Round(float64(m.v.index(x, m.w, len(m.bars)))))
	s := a.seriesFor(ind)
	if s == nil || i < 0 || i >= len(m.bars) {
		return v
	}
	best := float32(magnetRange)
	if mg.strength == magnetStrong {
		best = float32(math.Inf(1))
	}
	chosen := v
	for j := range kind.plots {
		if ind.plotHidden(kind, j) || j >= len(s.out) || i >= len(s.out[j]) {
			continue
		}
		c := s.out[j][i]
		if math.IsNaN(c) || math.IsInf(c, 0) {
			continue
		}
		if d := float32(math.Abs(float64(m.y(c) - y))); d < best {
			best, chosen = d, c
		}
	}
	if prec >= 0 {
		pow := math.Pow10(prec)
		chosen = math.Round(chosen*pow) / pow
	}
	return chosen
}

// movePaneAlert previews a new level without calling checkIndicatorAlerts.
func (a *application) movePaneAlert(id int64, ind *indicator, m mapper, x, y float32, mg magnet) {
	m.sc, m.ax = a.dragAlertScale, a.dragAlertAx // keep the pane's scale still during the gesture
	a.alertDragVal = a.paneAlertValue(ind, m, x, y, mg)
	a.cell.repaintData()
}

// endPaneAlertDrag commits the previewed level once and rebases the crossing
// baseline so moving the line across a quiet indicator does not fire.
func (a *application) endPaneAlertDrag() bool {
	id, indID, val := a.alertDragID, a.alertDragInd, a.alertDragVal
	a.drag, a.alertDragID, a.alertDragInd, a.alertDragVal = dragNone, 0, 0, 0
	al := a.alert(id)
	if al == nil || indID == 0 || al.Price == val {
		a.save()
		return false
	}
	al.Price = val
	if kind, ok := kindOf(al.IndKind); ok {
		if bars, _ := a.displayBars(); len(bars) > 0 {
			if s := a.evalIndAlertSeries(al, kind, bars, false); s != nil {
				if a.indAlertPrev == nil {
					a.indAlertPrev = map[int64]float64{}
				}
				a.indAlertPrev[al.ID] = s.at(al.IndItem, len(bars)-1)
			}
		}
	}
	a.save()
	return true
}
