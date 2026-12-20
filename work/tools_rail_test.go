package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Expanded, the rail is the window's left edge at full height, and there is
// a single one even when the layout has several charts.
func TestToolsRailWindowBounds(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	cursor, ok := tt.Find("光标")
	if !ok || cursor.X < 0 || cursor.X+cursor.W > toolsW {
		t.Fatalf("cursor button at %+v", cursor)
	}
	toggle, ok := tt.Find("画图工具栏：收起")
	if !ok || toggle.X < 0 || toggle.X+toggle.W > toolsW || toggle.Y+toggle.H > 820 {
		t.Fatalf("rail toggle at %+v", toggle)
	}
	if got := chartLeft(a); got != toolsW {
		t.Fatalf("chart starts at %v, want the rail's %v", got, toolsW)
	}
}

// A profile saved with the column folded still shows a handle at the left
// edge, and expanding it is persisted.
func TestToolsRailCollapsedProfile(t *testing.T) {
	a := testAppFrom(defaultSettings())
	a.set.DrawTools = false // a saved profile from before the rail
	a.file = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(a, true)
	if _, ok := tt.Find("光标"); ok {
		t.Fatal("a collapsed column still shows tool buttons")
	}
	handle, ok := tt.Find("画图工具栏：展开")
	if !ok || handle.X != 0 || handle.W > toolsFoldW {
		t.Fatalf("folded handle at %+v", handle)
	}
	if got := chartLeft(a); got != toolsFoldW {
		t.Fatalf("chart starts at %v, want the handle's %v", got, toolsFoldW)
	}
	click(t, tt, "画图工具栏：展开")
	if _, ok := tt.Find("光标"); !ok || !a.set.DrawTools {
		t.Fatal("expanding did not show the tools")
	}
	a.save()
	if s := loadSettings(a.file); !s.DrawTools {
		t.Fatal("expansion was not saved")
	}
}

// All five catalog groups are launchers, and their menus hold the tools
// that used to be fixed buttons (channel and rect included).
func TestToolsRailGroupCoverage(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	groups := []struct {
		menu string
		tool string
	}{
		{"更多线条工具", "平行通道"},
		{"更多预测和测量工具", "固定范围成交量分布"},
		{"更多形状与画笔工具", "矩形"},
		{"更多斐波那契工具", "趋势斐波那契扩展"},
		{"更多文字工具", "标注"},
	}
	for _, g := range groups {
		click(t, tt, g.menu)
		if _, ok := tt.Find(g.tool); !ok {
			t.Errorf("%s did not open a menu with %s", g.menu, g.tool)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
}

// Choosing from a group's menu arms the tool without drawing on the chart.
func TestToolsRailSelectFromPopover(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	click(t, tt, "更多线条工具")
	click(t, tt, "射线")
	if a.tool != "ray" || a.set.LineTool != "ray" {
		t.Fatalf("tool=%q last=%q", a.tool, a.set.LineTool)
	}
	if len(drawings(a)) != 0 || a.creating != nil {
		t.Fatalf("selecting from the menu drew %+v", drawings(a))
	}
	if _, ok := tt.Find("射线"); !ok {
		t.Fatal("the line launcher did not take up the chosen tool")
	}
	// A click on the rail itself still must not draw.
	click(t, tt, "更多斐波那契工具")
	if len(drawings(a)) != 0 {
		t.Fatalf("a rail click drew %+v", drawings(a))
	}
}

// A profile saved before the rail was docked gets it open once; an
// explicit false (or a later fold) is preserved across restarts.
func TestDrawToolsDockMigration(t *testing.T) {
	absent := parseSettings([]byte(`{"Symbol":"BTCUSDT","Interval":"1h"}`))
	if !absent.DrawTools || !absent.DrawToolsDockV1 {
		t.Fatalf("old profile: DrawTools=%v marker=%v", absent.DrawTools, absent.DrawToolsDockV1)
	}
	explicit := parseSettings([]byte(`{"Symbol":"BTCUSDT","Interval":"1h","DrawTools":false}`))
	if explicit.DrawTools || !explicit.DrawToolsDockV1 {
		t.Fatalf("explicit fold: DrawTools=%v marker=%v", explicit.DrawTools, explicit.DrawToolsDockV1)
	}
	fresh := parseSettings(nil)
	if !fresh.DrawTools || !fresh.DrawToolsDockV1 {
		t.Fatalf("fresh profile: DrawTools=%v marker=%v", fresh.DrawTools, fresh.DrawToolsDockV1)
	}
	a := testApp()
	a.file = filepath.Join(t.TempDir(), "settings.json")
	a.set.DrawTools = false
	a.save()
	back := loadSettings(a.file)
	if back.DrawTools || !back.DrawToolsDockV1 {
		t.Fatalf("folded profile after save: %v marker %v", back.DrawTools, back.DrawToolsDockV1)
	}
	if again := loadSettings(a.file); again.DrawTools {
		t.Fatal("a second start reopened a folded rail")
	}
}

// The folded handle fills the window's left edge, not just the tab row.
func TestToolsRailHandleFullHeight(t *testing.T) {
	a := testAppFrom(defaultSettings())
	a.set.DrawTools = false
	tt := newTester(a, true)
	handle, ok := tt.Find("画图工具栏：展开")
	if !ok {
		t.Fatal("no folded handle")
	}
	if handle.H < 700 || handle.X != 0 || handle.W > toolsFoldW {
		t.Fatalf("folded handle at %+v", handle)
	}
}
