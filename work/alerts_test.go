package main

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/pine"
)

func TestAlertSeriesBarConfirmation(t *testing.T) {
	a := testApp()
	script, err := pine.Compile("indicator(\"confirmation\")\nplot(barstate.isconfirmed ? close : 0)")
	if err != nil {
		t.Fatal(err)
	}
	kind := scriptKind("confirmation", script, "", "")
	al := priceAlert{ID: 1, Symbol: a.symbol, Interval: a.interval}
	s := a.evalIndAlertSeries(&al, &kind, a.bars, false)
	last := len(a.bars) - 1
	vm := s.vm
	if s.at(0, last) != 0 {
		t.Fatal("open bar marked confirmed")
	}
	a.evalIndAlertSeries(&al, &kind, a.bars, true)
	if s.vm != vm || s.at(0, last) != a.bars[last].C {
		t.Fatal("confirmation did not update the existing Pine machine")
	}
}

func TestDeleteIndicatorAlertReleasesState(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	a.addAlert(priceAlert{Symbol: a.symbol, Interval: a.interval, Cond: "up", IndKind: "ma", IndParams: "20", Price: 100})
	id := a.alertID
	if _, prev := a.indAlertPrev[id]; !prev || !a.indAlertSeen[id] || a.indAlertSeries[id] == nil {
		t.Fatal("indicator was not seeded")
	}
	a.openAlerts(0)
	tt.Frame()
	click(t, tt, "删除警报")
	_, prev := a.indAlertPrev[id]
	_, seen := a.indAlertSeen[id]
	_, series := a.indAlertSeries[id]
	if len(a.set.Alerts) != 0 || prev || seen || series {
		t.Fatal("deleted indicator alert retained evaluation state")
	}
}

// hookCall is a webhook POST a test server heard.
type hookCall struct{ contentType, body string }

// hookServer is a webhook answering status, and the POSTs it heard; the
// app posts to it at once.
func hookServer(t *testing.T, a *application, status int) (*httptest.Server, *[]hookCall) {
	t.Helper()
	var calls []hookCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, hookCall{r.Header.Get("Content-Type"), string(b)})
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	a.webhookHTTP = srv.Client()
	a.spawn = func(f func()) { f() }
	return srv, &calls
}

// A message's placeholders are filled in as TradingView fills them.
func TestAlertMessagePlaceholders(t *testing.T) {
	a := testApp()
	now := time.Date(2026, 12, 6, 12, 30, 0, 0, time.UTC)
	bar := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).UnixMilli()
	al := priceAlert{Symbol: "BTCUSDT", Price: 85000, Cond: "up", Interval: "4h"}
	got := a.alertMessage(al, "{{ticker}} {{exchange}} {{close}} {{price}} {{interval}} {{time}} {{timenow}} | {{condition}}", 85012.5, bar, now)
	want := "BTCUSDT Binance 85012.50 85000.00 240 2026-12-06T12:00:00Z 2026-12-06T12:30:00Z | BTCUSDT 上穿 85,000.00"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	cond := priceAlert{Symbol: "BTCUSDT", Cond: "cond", IndKind: "pine:X", IndLabel: "X · Breakout"}
	if got := a.alertMessage(cond, "{{price}} at {{time}}", 101.25, 0, now); got != "101.25 at 2026-12-06T12:30:00Z" {
		t.Fatalf("a condition's price and time: %q", got)
	}
}

// A fired alert's message, filled in, goes on the chart, the desktop and
// its webhook: as JSON when it is JSON, else as text; no message sends the
// default text.
func TestAlertWebhookAndChannels(t *testing.T) {
	a := savedApp(t)
	srv, calls := hookServer(t, a, http.StatusOK)
	var desk []string
	var sounds []int64
	a.notifyDesktop = func(title, body string) { desk = append(desk, body) }
	a.playAlertSound = func(al priceAlert) { sounds = append(sounds, al.ID) }
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 100, Cond: "up", Once: true, Webhook: srv.URL,
		Note: `{"ticker":"{{ticker}}","close":{{close}}}`})
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 110, Cond: "up", Once: true, Webhook: srv.URL, Note: "buy {{ticker}}"})
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 120, Cond: "up", Once: true, Webhook: srv.URL, NoToast: true, NoDesktop: true})
	a.notices = nil
	a.checkAlerts("ETHUSDT", 90)
	a.checkAlerts("ETHUSDT", 125)
	want := []hookCall{
		{"application/json; charset=utf-8", `{"ticker":"ETHUSDT","close":125.0000}`},
		{"text/plain; charset=utf-8", "buy ETHUSDT"},
		{"text/plain; charset=utf-8", "警报触发：ETHUSDT 上穿 120.0000"},
	}
	if fmt.Sprint(*calls) != fmt.Sprint(want) {
		t.Fatalf("posted %q\nwant   %q", *calls, want)
	}
	if len(desk) != 2 || !strings.HasSuffix(desk[1], "\nbuy ETHUSDT") || len(a.notices) != 2 {
		t.Fatalf("the third told the chart or desktop: desktop %q, %d notices", desk, len(a.notices))
	}
	if len(sounds) != 3 {
		t.Fatalf("sounded %d times, want once for each of the three fired alerts", len(sounds))
	}
	for _, al := range a.set.Alerts {
		if al.WebhookErr != "" {
			t.Fatalf("a webhook answered 200 kept an error: %+v", al)
		}
	}
}

// The alert sound is a setting: turning it off silences every channel
// without touching toasts, desktop notifications or webhooks.
func TestAlertSoundToggle(t *testing.T) {
	a := savedApp(t)
	sounds := 0
	a.playAlertSound = func(priceAlert) { sounds++ }
	a.addAlert(priceAlert{Symbol: "BTCUSDT", Price: 100, Cond: "cross"})
	a.set.Chart.AlertSound = false
	a.checkAlerts("BTCUSDT", 101)
	a.checkAlerts("BTCUSDT", 99)
	if sounds != 0 {
		t.Fatalf("sounded %d times with the setting off", sounds)
	}
	a.set.Chart.AlertSound = true
	a.set.Alerts[0].TriggeredAt = 0 // the one-minute cooldown is by design
	a.checkAlerts("BTCUSDT", 103)
	if sounds != 1 {
		t.Fatalf("sounded %d times with the setting on, want 1", sounds)
	}
	a.save()
	if !loadSettings(a.file).Chart.AlertSound {
		t.Fatal("the alert sound setting did not survive a save")
	}
}

// A webhook answering other than 2xx, or too slow, is kept on the alert
// and said on the chart; the next good POST clears it.
func TestAlertWebhookFailures(t *testing.T) {
	a := savedApp(t)
	srv, _ := hookServer(t, a, http.StatusInternalServerError)
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 100, Cond: "cross", Webhook: srv.URL})
	a.checkAlerts("ETHUSDT", 90)
	a.checkAlerts("ETHUSDT", 101)
	if got := a.set.Alerts[0].WebhookErr; got != "HTTP 500 Internal Server Error" || !noticeHas(a, "警报的 Webhook 没发出去") {
		t.Fatalf("a 500 kept %q", got)
	}
	if loadSettings(a.file).Alerts[0].WebhookErr == "" {
		t.Fatal("the error was not saved")
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	t.Cleanup(slow.Close)
	a.webhookHTTP = &http.Client{Timeout: 50 * time.Millisecond}
	a.set.Alerts[0].Webhook = slow.URL
	a.set.Alerts[0].TriggeredAt = 0
	a.checkAlerts("ETHUSDT", 99)
	if got := a.set.Alerts[0].WebhookErr; !strings.Contains(got, "Timeout") || strings.Contains(got, slow.URL) {
		t.Fatalf("a timeout kept %q", got)
	}

	ok, _ := hookServer(t, a, http.StatusNoContent)
	a.set.Alerts[0].Webhook = ok.URL
	a.set.Alerts[0].TriggeredAt = 0
	a.checkAlerts("ETHUSDT", 101)
	if got := a.set.Alerts[0].WebhookErr; got != "" {
		t.Fatalf("a 204 kept %q", got)
	}
}

// Alerts saved before messages, channels and expiry fire as they did: on
// the chart and the desktop, with their note, never expiring.
func TestAlertLegacySettings(t *testing.T) {
	s := parseSettings([]byte(`{"Alerts":[{"id":4,"symbol":"ETHUSDT","price":100,"cond":"up","note":"old note","once":true,"active":true}]}`))
	a := savedApp(t)
	a.set.Alerts, a.alertID = s.Alerts, 4
	var desk []string
	a.notifyDesktop = func(title, body string) { desk = append(desk, body) }
	a.checkAlerts("ETHUSDT", 90)
	a.checkAlerts("ETHUSDT", 101)
	if len(desk) != 1 || !strings.HasSuffix(desk[0], "\nold note") || !noticeHas(a, "old note") || a.set.Alerts[0].Active {
		t.Fatalf("desktop %q, %+v", desk, a.set.Alerts[0])
	}
}

// An alert past its time stops watching without firing.
func TestAlertExpires(t *testing.T) {
	a := savedApp(t)
	var desk []string
	a.notifyDesktop = func(title, body string) { desk = append(desk, body) }
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 100, Cond: "up", ExpiresAt: time.Now().Add(-time.Minute).UnixMilli()})
	a.addAlert(priceAlert{Symbol: "ETHUSDT", Price: 100, Cond: "up", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()})
	a.checkAlerts("ETHUSDT", 90)
	a.checkAlerts("ETHUSDT", 101)
	if len(desk) != 1 || a.set.Alerts[0].Active || a.set.Alerts[0].TriggeredAt != 0 || !a.set.Alerts[1].Active {
		t.Fatalf("desktop %q, %+v", desk, a.set.Alerts)
	}
	if loadSettings(a.file).Alerts[0].Active {
		t.Fatal("the expired alert was saved watching")
	}
}

// The alerts dialog makes an alert with a message, a webhook and an
// expiry, refusing a webhook that is not a web address; 编辑 changes it.
func TestAlertsDialogMessageWebhookEdit(t *testing.T) {
	a := savedApp(t)
	tt := newTester(a, true)
	click(t, tt, "警报")
	if !tt.HasText(lang.F("可用占位符：%s", alertPlaceholders)) {
		t.Fatal("the dialog does not list the placeholders")
	}
	click(t, tt, "弹出提示")
	click(t, tt, "Webhook")
	a.af.price, a.af.note, a.af.webhook = "90000", "{{ticker}} up", "ftp://example.com/hook"
	click(t, tt, "创建警报")
	shot(t, tt, "alerts-webhook-invalid")
	if len(a.set.Alerts) != 0 || !tt.HasText(lang.T("Webhook 地址要是 http:// 或 https:// 开头的网址")) {
		t.Fatalf("an ftp webhook: %+v", a.set.Alerts)
	}
	a.af.webhook = " https://example.com/hook "
	a.af.expiry = "7d"
	click(t, tt, "创建警报")
	if len(a.set.Alerts) != 1 {
		t.Fatalf("%d alerts", len(a.set.Alerts))
	}
	al := a.set.Alerts[0]
	week := time.Now().AddDate(0, 0, 7).UnixMilli()
	if al.Note != "{{ticker}} up" || al.Webhook != "https://example.com/hook" || !al.NoToast || al.NoDesktop ||
		al.ExpiresAt < week-60_000 || al.ExpiresAt > week {
		t.Fatalf("made %+v", al)
	}
	if !a.af.noToast || !a.af.hook {
		t.Fatal("the next alert's form forgot the channels")
	}

	click(t, tt, "编辑这个警报")
	if a.af.editID != al.ID || a.af.note != al.Note || a.af.expiry != "keep" || !tt.HasText("保存警报") {
		t.Fatalf("editing: %+v", a.af)
	}
	click(t, tt, "Webhook")
	a.af.price, a.af.note = "91000", "changed"
	click(t, tt, "保存警报")
	got := a.set.Alerts[0]
	if len(a.set.Alerts) != 1 || got.Price != 91000 || got.Note != "changed" || got.Webhook != "" || got.ExpiresAt != al.ExpiresAt || a.af.editID != 0 {
		t.Fatalf("edited %+v, form %+v", got, a.af)
	}
	if kept := loadSettings(a.file).Alerts; len(kept) != 1 || kept[0] != got {
		t.Fatalf("kept %+v", kept)
	}

	// Saving an already-expired alert without choosing a new expiry clears
	// the stale timestamp so it actually resumes watching.
	a.set.Alerts[0].ExpiresAt = time.Now().Add(-time.Hour).UnixMilli()
	a.set.Alerts[0].Active = false
	tt.Frame()
	click(t, tt, "编辑这个警报")
	click(t, tt, "保存警报")
	if resumed := a.set.Alerts[0]; !resumed.Active || resumed.ExpiresAt != 0 {
		t.Fatalf("resumed expired alert: %+v", resumed)
	}
}

// The alerts dialog, a new alert's form and an alert's edit, shows no
// Chinese in English.
func TestAlertsDialogEnglish(t *testing.T) {
	lang.Set("en")
	t.Cleanup(func() { lang.Set("") })
	a := savedApp(t)
	a.set.Alerts = []priceAlert{{ID: 1, Symbol: "BTCUSDT", Price: 90000, Cond: "up", Active: true, Note: "hi",
		Webhook: "https://example.com", WebhookErr: "HTTP 500 Internal Server Error", ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}}
	a.alertID = 1
	tt := newTester(a, true)
	click(t, tt, "Alert")
	click(t, tt, "Webhook")
	shot(t, tt, "alerts-en")
	click(t, tt, "Edit this alert")
	shot(t, tt, "alerts-en-edit")
	for _, s := range tt.Texts() {
		if han(s) {
			t.Errorf("Chinese: %q", s)
		}
	}
}

// A price alert's dashed line is grabbed with the pointer and moves to the
// price under it. Dragging a level must not fire it, pan the chart or
// change any other alert.
func TestDragAlertPrice(t *testing.T) {
	a := savedApp(t)
	a.set.Magnet = false
	price := a.bars[500].C
	a.set.Alerts = []priceAlert{{ID: 7, Symbol: a.symbol, Price: price, Cond: "cross", Active: true}}
	a.alertID = 7
	tt := newTester(a, true)
	m := a.mapper()
	x, y := float32(300), m.y(price)
	if y < 0 || y > m.h {
		t.Fatalf("alert line at y=%g outside the %g-high plot", y, m.h)
	}
	offset := a.view.offset
	a.notices = nil

	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y, Button: -1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y, Button: 0, Clicks: 1})
	if a.drag != dragAlert || a.alertDrag == nil || a.alertDrag.id != 7 {
		t.Fatalf("press did not take the alert: drag=%d", a.drag)
	}
	dy := float32(40)
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y + dy, Button: 0})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y + dy, Button: 0})

	// The mapper is rebuilt each frame; compare against the scale now laid
	// out, as the drag itself did.
	now := a.mapper()
	want := a.roundPrice(a.symbol, now.sc.at(y+dy, now.ax))
	if got := a.set.Alerts[0].Price; math.Abs(got-want) > 0.01 {
		t.Fatalf("alert price = %g, want %g", got, want)
	}
	if a.drag != dragNone || a.alertDrag != nil {
		t.Fatalf("drag left state: %d, %+v", a.drag, a.alertDrag)
	}
	if a.view.offset != offset || len(a.notices) != 0 {
		t.Fatalf("drag panned the chart or fired the alert: offset %g -> %g, notices %v", offset, a.view.offset, a.notices)
	}
	if got := loadSettings(a.file).Alerts; len(got) != 1 || math.Abs(got[0].Price-want) > 0.01 {
		t.Fatalf("moved alert was not saved: %+v", got)
	}

	// A press away from the line leaves it alone.
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerPress, X: x, Y: y + 40, Button: 0, Clicks: 1})
	feedPlot(tt, a, ui.PointerEvent{Kind: ui.PointerRelease, X: x, Y: y + 40, Button: 0})
	if math.Abs(a.set.Alerts[0].Price-want) > 0.01 || a.drag == dragAlert {
		t.Fatal("a press off the alert moved or took it")
	}
}
