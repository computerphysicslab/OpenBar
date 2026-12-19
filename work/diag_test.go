package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"candle/market"
)

func diagLines(t *testing.T, dir string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, diagFile))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestDiagWritesJSONAndFiltersLevel(t *testing.T) {
	dir := t.TempDir()
	d := newDiag(dir, slog.LevelInfo)
	defer d.finish("test")
	d.debug("hidden", "test")
	d.info("shown", "test", "count", 3)
	lines := diagLines(t, dir)
	if len(lines) != 1 {
		t.Fatalf("lines %d, want 1: %v", len(lines), lines)
	}
	if lines[0]["msg"] != "shown" || lines[0]["component"] != "test" {
		t.Fatalf("line %v", lines[0])
	}
	if lines[0]["count"] != float64(3) {
		t.Fatalf("count %v", lines[0]["count"])
	}
	if lines[0]["run"] == "" || lines[0]["seq"] == nil {
		t.Fatalf("missing run/seq: %v", lines[0])
	}
}

func TestDiagRotatesAtRecordBoundary(t *testing.T) {
	dir := t.TempDir()
	d := newDiag(dir, slog.LevelInfo)
	defer d.finish("test")
	line := []byte(`{"msg":"` + strings.Repeat("x", 4000) + `"}` + "\n")
	for i := 0; i < 300; i++ {
		if _, err := d.w.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, diagBackup)); err != nil {
		t.Fatalf("no rotated backup: %v", err)
	}
	for _, name := range []string{diagFile, diagBackup} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > diagMaxBytes {
			t.Fatalf("%s is %d bytes, over the cap", name, len(data))
		}
		for _, l := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatalf("%s has a broken line: %v", name, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "crash.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the app log must not touch MyGo's crash.log")
	}
}

func TestDiagRedactsAtSource(t *testing.T) {
	dir := t.TempDir()
	d := newDiag(dir, slog.LevelDebug)
	const secret = "MI_API_KEY=super-secret-value-12345"
	d.warn("feed.end", "feed", "err", diagErrClass(errors.New("Bearer "+secret)), "path", diagFileState("/home/jips/"+secret))
	d.info("tool.pick", "tools", "kind", "trend")
	stack := sanitizedStack()
	d.finish("test")
	data, err := os.ReadFile(filepath.Join(dir, diagFile))
	if err != nil {
		t.Fatal(err)
	}
	all := string(data) + stack
	for _, bad := range []string{secret, "super-secret", "0x", "/home/"} {
		if strings.Contains(all, bad) {
			t.Fatalf("log leaked %q:\n%s", bad, all)
		}
	}
	if strings.TrimSpace(stack) == "" {
		t.Fatal("empty sanitized stack")
	}
}

func TestDisabledDiagHasNoIO(t *testing.T) {
	dir := t.TempDir()
	d := disabledDiag()
	d.info("nothing", "test")
	d.warn("nothing", "test")
	d.nextOp()
	d.finish("test")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("disabled diag wrote %v", entries)
	}
}

func TestDiagFinishOnce(t *testing.T) {
	dir := t.TempDir()
	d := newDiag(dir, slog.LevelInfo)
	d.info("pick.begin", "symbol", "op", uint64(7))
	d.finish("normal")
	d.finish("again")
	lines := diagLines(t, dir)
	finishes, rings := 0, 0
	for _, l := range lines {
		switch l["msg"] {
		case "finish":
			finishes++
		case "last_actions":
			rings++
			marks, ok := l["marks"].([]any)
			if !ok || len(marks) < 1 {
				t.Fatalf("last_actions %v", l["marks"])
			}
			first, _ := marks[0].(map[string]any)
			if first["msg"] != "pick.begin" {
				t.Fatalf("first mark %v", first)
			}
		}
	}
	if finishes != 1 || rings != 1 {
		t.Fatalf("finishes=%d rings=%d", finishes, rings)
	}
}

// A batch queued for one asset keeps its generation after the chart has
// switched: the trace must not label a stale callback with the new asset.
func TestSwitchTraceKeepsGeneration(t *testing.T) {
	dir := t.TempDir()
	prev := activeDiag
	activeDiag = newDiag(dir, slog.LevelDebug)
	defer func() { activeDiag.finish("test"); activeDiag = prev }()

	var queue []func()
	a := newApplication(defaultSettings(), "", market.Binance{HTTP: offlineHTTP}, func(f func()) { queue = append(queue, f) })
	a.spawn = func(func()) {}
	owner := a.activeCell()
	a.postStream("BTCUSDT", owner, func() {}) // queued before the switch
	gen := owner.gen
	owner.gen++ // the asset switch discards the old batch
	queued := queue[0]
	queued() // applied on the main thread, after the switch

	var sawQueued bool
	for _, l := range diagLines(t, dir) {
		if l["msg"] == "stream.queued" {
			sawQueued = true
			if l["owner_gen"] != float64(gen) {
				t.Fatalf("owner_gen=%v, want the queued %d, not %d", l["owner_gen"], gen, owner.gen)
			}
		}
	}
	if !sawQueued {
		t.Fatal("no stream.queued line")
	}
}
