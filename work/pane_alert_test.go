package main

import (
	"strconv"
	"strings"
	"testing"
)

// A pointer over an indicator pane resolves the target of that pane's
// indicator: a plot criterion near the pointer.
func TestPaneAlertTargetPicksNearestPlot(t *testing.T) {
	a := withIndicators("rsi")
	newTester(a, true)
	_, py, value := paneForTest(t, a)
	hx := a.plotOffset() + 50
	hy := py + value
	target := a.paneAlertTarget(hx, hy)
	if target == "" || !strings.HasPrefix(target, "plot:") {
		t.Fatalf("target %q is not a plot criterion", target)
	}
	idStr, itemStr, _ := strings.Cut(strings.TrimPrefix(target, "plot:"), ":")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id != a.indicators[0].ID {
		t.Fatalf("target %q: id %v err %v", target, id, err)
	}
	item, err := strconv.Atoi(itemStr)
	if err != nil || item < 0 {
		t.Fatalf("target %q: bad item %d %v", target, item, err)
	}
}

func TestPaneAlertTargetOutsidePane(t *testing.T) {
	a := withIndicators("rsi")
	newTester(a, true)
	if got := a.paneAlertTarget(a.plotOffset()+50, -100); got != "" {
		t.Fatalf("target %q for an empty pane", got)
	}
}

// openAlertTarget preselects the indicator criterion.
func TestOpenAlertTargetPreselectsPlot(t *testing.T) {
	a := withIndicators("rsi")
	newTester(a, true)
	_, py, value := paneForTest(t, a)
	target := a.paneAlertTarget(a.plotOffset()+50, py+value)
	if target == "" {
		t.Fatal("no target")
	}
	a.openAlertTarget(target)
	if a.af.target != target {
		t.Fatalf("af target %q, want %q", a.af.target, target)
	}
}
