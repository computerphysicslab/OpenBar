package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// F11 and the in-canvas 工具 item must both reach the OS window. The native
// menu exists only on macOS, so without this control Linux has no way in.
func TestFullscreenShortcutAndMenu(t *testing.T) {
	a := testApp()
	calls := 0
	a.toggleFullscreen = func() { calls++ }
	tt := newTester(a, true)

	tt.Key(0, ui.KeyF11)
	tt.Frame()
	if calls != 1 {
		t.Fatalf("F11 toggled %d times, want 1", calls)
	}

	click(t, tt, "工具")
	click(t, tt, "进入全屏幕")
	if calls != 2 {
		t.Fatalf("menu toggled %d times in total, want 2", calls)
	}
}
