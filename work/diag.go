package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// diag is the process's diagnostic trace. It is separate from MyGo's
// crash.log: panics go there too, but a clean exit, an os.Exit and an outside
// kill leave that file empty. These lines are written as they happen.
//
// One diag per process. Tests use disabledDiag(), which does no I/O at all.
// Nothing here reads the environment, starts goroutines or opens files from
// init or from newApplication; main sets activeDiag once, before the UI.
const (
	diagFile     = "openbar.jsonl"
	diagBackup   = "openbar.jsonl.1"
	diagMaxBytes = 1 << 20 // 1 MiB per file, two files
	diagRingSize = 32      // the last transitions, dumped on a clean finish
)

var activeDiag = disabledDiag()

type diagMark struct {
	Time      string `json:"time"`
	Msg       string `json:"msg"`
	Component string `json:"component"`
	Run       string `json:"run"`
	Seq       uint64 `json:"seq"`
}

type diag struct {
	w             *diagWriter
	log           *slog.Logger
	run           string
	seq           atomic.Uint64
	op            atomic.Uint64
	mu            sync.Mutex
	ring          [diagRingSize]diagMark
	ringAt, ringN int
	done          atomic.Bool
	level         slog.Level
}

// disabledDiag is the no-op used by every test and by a failed log setup.
func disabledDiag() *diag { return &diag{level: slog.LevelError + 1} }

// diagLevel reads only the explicit environment variable, only in main.
func diagLevel() slog.Level {
	switch strings.ToLower(os.Getenv("OPENBAR_LOG")) {
	case "off":
		return slog.LevelError + 1
	case "debug":
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}

// newDiag opens dir/openbar.jsonl, appending to what an earlier run left.
// A failure disables logging; the app must never close because of a log.
func newDiag(dir string, level slog.Level) *diag {
	if dir == "" {
		return disabledDiag()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return disabledDiag()
	}
	path := filepath.Join(dir, diagFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return disabledDiag()
	}
	st, err := f.Stat()
	size := int64(0)
	if err == nil {
		size = st.Size()
	}
	d := &diag{
		w:     &diagWriter{f: f, path: path, size: size},
		run:   runID(),
		level: level,
	}
	d.log = slog.New(slog.NewJSONHandler(d.w, &slog.HandlerOptions{Level: level}))
	return d
}

// runID is a short per-process tag, not a persistent identifier.
func runID() string {
	n := time.Now().UnixNano() ^ int64(os.Getpid())
	h := strconv.FormatUint(uint64(n), 16)
	if len(h) < 6 {
		h = strings.Repeat("0", 6-len(h)) + h
	}
	return h[len(h)-6:]
}

// enabled reports whether anything would be written.
func (d *diag) enabled() bool { return d != nil && d.log != nil }

// op is a local number for a user action, carried through the callbacks it
// spawns. Never keep a single "last op": a stale callback must keep its own.
func (d *diag) nextOp() uint64 {
	if !d.enabled() {
		return 0
	}
	return d.op.Add(1)
}

// record keeps a small, sanitified transition for the final last_actions line.
func (d *diag) record(m diagMark) {
	d.mu.Lock()
	d.ring[d.ringAt] = m
	d.ringAt = (d.ringAt + 1) % diagRingSize
	if d.ringN < diagRingSize {
		d.ringN++
	}
	d.mu.Unlock()
}

// writeAt emits one structured line. Keys are fixed; args are typed, small
// values, never user text, paths, URLs, errors' text or settings.
func (d *diag) writeAt(level slog.Level, msg, component string, args ...any) {
	if d == nil || !d.enabled() || !d.log.Enabled(context.Background(), level) {
		return
	}
	seq := d.seq.Add(1)
	kv := make([]any, 0, len(args)+6)
	kv = append(kv, "component", component, "run", d.run, "seq", seq)
	kv = append(kv, args...)
	d.log.Log(context.Background(), level, msg, kv...)
	if level >= slog.LevelInfo {
		d.record(diagMark{Time: time.Now().UTC().Format(time.RFC3339Nano), Msg: msg, Component: component, Run: d.run, Seq: seq})
	}
}

func (d *diag) info(msg, component string, args ...any) {
	d.writeAt(slog.LevelInfo, msg, component, args...)
}
func (d *diag) warn(msg, component string, args ...any) {
	d.writeAt(slog.LevelWarn, msg, component, args...)
}
func (d *diag) debug(msg, component string, args ...any) {
	d.writeAt(slog.LevelDebug, msg, component, args...)
}

// finish dumps the ring and closes the file, once. Call it on every explicit
// exit path; a panic or a kill will not reach it, which is why the important
// milestones are also written when they happen.
func (d *diag) finish(reason string) {
	if !d.enabled() || !d.done.CompareAndSwap(false, true) {
		return
	}
	d.info("finish", "app", "reason", reason)
	d.mu.Lock()
	n := d.ringN
	start := (d.ringAt - n + diagRingSize) % diagRingSize
	marks := make([]diagMark, 0, n)
	for i := 0; i < n; i++ {
		marks = append(marks, d.ring[(start+i)%diagRingSize])
	}
	d.mu.Unlock()
	b, err := json.Marshal(struct {
		Time  string     `json:"time"`
		Msg   string     `json:"msg"`
		Run   string     `json:"run"`
		Marks []diagMark `json:"marks"`
	}{time.Now().UTC().Format(time.RFC3339Nano), "last_actions", d.run, marks})
	if err == nil && d.w != nil {
		_, _ = d.w.Write(append(b, '\n'))
		d.w.close()
	}
}

// tracePanic is the direct defer in main's goroutine: recover, write a
// sanitized stack, then re-panic so MyGo's own crash.log still sees it.
func (d *diag) tracePanic(component string) {
	if r := recover(); r != nil {
		d.writeAt(slog.LevelError, "panic", component, "stack", sanitizedStack())
		d.finish("panic")
		panic(r)
	}
}

// sanitizedStack has function names only: no file paths, no arguments, no
// panic value. It never calls err.Error() on user data.
func sanitizedStack() string {
	pcs := make([]uintptr, 16)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	names := make([]string, 0, n)
	for {
		f, more := frames.Next()
		name := f.Function
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		names = append(names, name)
		if !more || len(names) == 12 {
			break
		}
	}
	return strings.Join(names, "\n")
}

// diagFileState reports only the readability of a path, never the path itself.
func diagFileState(path string) string {
	if path == "" {
		return "none"
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "missing"
		}
		return "unreadable"
	}
	return "readable"
}

// diagErrClass classifies by kind, so an error's text (which may hold a URL,
// a symbol or a token) never reaches the log.
func diagErrClass(err error) string {
	if err == nil {
		return "none"
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, os.ErrPermission):
		return "permission"
	case errors.Is(err, os.ErrNotExist):
		return "missing"
	default:
		return "other"
	}
}

// diagWriter is the one writer/rotator. No buffering: a milestone reaches the
// OS before the operation it describes. Rotation keeps two whole JSON lines.
type diagWriter struct {
	mu   sync.Mutex
	f    *os.File
	path string
	size int64
}

func (w *diagWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return len(p), nil
	}
	if len(p) > 1<<12 { // one line must never grow past 4 KiB
		p = p[:1<<12]
	}
	if w.size+int64(len(p)) > diagMaxBytes {
		w.rotate()
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *diagWriter) rotate() {
	backup := filepath.Join(filepath.Dir(w.path), diagBackup)
	_ = w.f.Close()
	_ = os.Remove(backup)
	_ = os.Rename(w.path, backup)
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		w.f = nil
		w.size = 0
		return
	}
	w.f, w.size = f, 0
}

func (w *diagWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f != nil {
		_ = w.f.Close()
		w.f = nil
	}
}
