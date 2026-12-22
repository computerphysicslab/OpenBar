package main

import "strconv"

// alertDragSession is the single in-progress alert drag, whether the alert
// watches a price or an indicator's plot. Moving only updates value;
// checkAlerts/checkIndicatorAlerts keep reading the confirmed al.Price.
type alertDragSession struct {
	id, indID        int64
	item             int
	orig, value      float64
	symbol, interval string
	scale            prices
	ax               axis
}

// isDraggingAlert reports whether al is the one being edited, so an
// evaluator can skip exactly that alert without silencing the others.
func (a *application) isDraggingAlert(id int64) bool {
	return a.drag == dragAlert && a.alertDrag != nil && a.alertDrag.id == id
}

// displayAlertLevel is what the line and its axis label show.
func (a *application) displayAlertLevel(al *priceAlert) float64 {
	if a.isDraggingAlert(al.ID) {
		return a.alertDrag.value
	}
	return al.Price
}

// beginAlertDrag starts a provisional edit from the alert's confirmed value.
func (a *application) beginAlertDrag(id, indID int64, item int, m mapper) bool {
	al := a.alert(id)
	// Do not edit the same alert from the form and from a drag at once.
	if al == nil || !al.Active || a.alertDrag != nil || (a.alertsOpen && a.af.editID == id) {
		return false
	}
	if indID != 0 {
		if a.indicatorByID(indID) == nil || item < 0 {
			return false
		}
	}
	a.alertDrag = &alertDragSession{
		id: id, indID: indID, item: item, orig: al.Price, value: al.Price,
		symbol: a.symbol, interval: a.interval, scale: m.sc, ax: m.ax,
	}
	a.drag = dragAlert
	return true
}

// updateAlertDrag previews a new level without touching al.Price. A stale
// context cancels the gesture instead of committing against new data.
func (a *application) updateAlertDrag(x, y float32, mg magnet) {
	d := a.alertDrag
	if d == nil {
		return
	}
	if a.symbol != d.symbol || a.interval != d.interval || a.alert(d.id) == nil {
		a.finishAlertDrag(false)
		return
	}
	var m mapper
	if d.indID != 0 {
		var ok bool
		m, _, ok = a.mapperForPane(strconv.FormatInt(d.indID, 10))
		if !ok || a.indicatorByID(d.indID) == nil {
			a.finishAlertDrag(false)
			return
		}
		m.sc, m.ax = d.scale, d.ax // freeze the scale for the whole gesture
		d.value = a.paneAlertValue(a.indicatorByID(d.indID), m, x, y, mg)
	} else {
		m = a.mapper()
		m.sc, m.ax = d.scale, d.ax
		d.value = a.roundPrice(d.symbol, m.snap(x, y, mg).P)
	}
	a.cell.repaintData()
}

// finishAlertDrag ends the gesture once. On commit it writes the provisional
// level; on cancel it restores the original. Both paths rebase the edited
// alert's crossing baseline so a paused interval cannot fire retrospectively.
func (a *application) finishAlertDrag(commit bool) {
	d := a.alertDrag
	a.alertDrag, a.drag = nil, dragNone
	if d == nil {
		return
	}
	defer a.cell.repaintData()
	al := a.alert(d.id)
	if a.symbol != d.symbol || a.interval != d.interval || al == nil ||
		al.Symbol != d.symbol || (al.Interval != "" && al.Interval != d.interval) {
		return // the chart's or the alert's context changed: discard without a stale commit
	}
	if d.indID != 0 {
		ind := a.indicatorByID(d.indID)
		kind, ok := kindOf(al.IndKind)
		if !ok || ind == nil || ind.ID != d.indID || ind.Kind != al.IndKind ||
			encodeIndParams(ind.Params) != al.IndParams || ind.Source != al.IndSource {
			return
		}
		// Rebase the per-alert indicator baseline to the last plot value,
		// whether we committed or cancelled.
		if bars, _ := a.displayBars(); len(bars) > 0 {
			if s := a.evalIndAlertSeries(al, kind, bars, false); s != nil {
				if a.indAlertPrev == nil {
					a.indAlertPrev = map[int64]float64{}
				}
				a.indAlertPrev[al.ID] = s.at(al.IndItem, len(bars)-1)
			}
		}
	}
	// For price alerts alertPrev is per symbol and keeps advancing on every
	// tick while this alert is skipped, so no rebase is needed.
	value := d.orig
	if commit {
		value = d.value
	}
	if al.Price != value {
		al.Price = value
		a.save()
	}
}

// hitAlertLine is the draggable alert line under chart coordinates hx, hy,
// shared by the cursor and the press handler so they cannot disagree.
func (a *application) hitAlertLine(hx, hy float32) (id, indID int64, item int, ok bool) {
	if pn, found := a.paneAt(hy); found {
		ind := a.indicatorByID(a.indicators[pn.idx].ID)
		if ind == nil {
			return
		}
		pa := a.hitPaneAlert(ind, hy-pn.y)
		if pa.ID != 0 {
			return pa.ID, ind.ID, pa.Item, true
		}
		return
	}
	if hy >= a.plotH || hx < a.plotOffset() || hx-a.plotOffset() >= a.plotW {
		return
	}
	if id = a.hitAlert(a.mapper(), hx-a.plotOffset(), hy); id != 0 {
		return id, 0, 0, true
	}
	return 0, 0, 0, false
}
