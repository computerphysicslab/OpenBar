//go:build !signalbot

// Command candle is a candlestick chart of Binance's spot markets.
package main

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	_ "time/tzdata" // the zones the settings offer, on machines without Go

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/locales/zh-Hans" // MyGo's own controls and menus in Chinese
	_ "github.com/egoist/mygo/locales/zh-Hant"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
	"candle/secret"
)

func main() {
	// The trace is installed before anything that can end the process.
	// A failure only disables logging; it never stops the app.
	logDir, _ := mygo.App.Path(mygo.PathLogs)
	activeDiag = newDiag(logDir, diagLevel())
	defer activeDiag.finish("main_return")
	defer activeDiag.tracePanic("main")
	activeDiag.info("run.start", "app", "goos", runtime.GOOS, "goarch", runtime.GOARCH, "log", diagLevel().String())
	activeDiag.info("instance_lock.begin", "app")
	if !mygo.App.RequestSingleInstanceLock() {
		activeDiag.info("instance_lock.result", "app", "granted", false)
		activeDiag.finish("rejected_single_instance")
		return
	}
	activeDiag.info("instance_lock.result", "app", "granted", true)
	hideAppFiles()
	file := settingsPath()
	if file != "" {
		vault = secret.System(filepath.Dir(file))
	}
	// MyGo's updater asks GitHub with http.DefaultClient: the system proxy
	// for it too.
	http.DefaultTransport.(*http.Transport).Proxy = market.SystemProxy
	tr := http.DefaultTransport.(*http.Transport).Clone()
	bin := market.Binance{HTTP: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
	var win *mygo.Window
	set := loadSettings(file)
	activeDiag.info("settings.read", "app", "state", diagFileState(file), "favorites", len(set.FavTools), "migrated", set.FavTriangleAdded)
	applyTheme(set.Chart.Theme)
	// Goroutines can post before WhenReady below has made win (seen on
	// Windows); WhenReady queues them until then and runs them after it.
	a := newApplication(set, file, bin, func(fn func()) {
		mygo.App.WhenReady(func() { win.Update(fn) })
	})
	a.postModel = mygo.App.WhenReady
	a.upd = myGoUpdates()
	a.icons.dir = iconDir()
	a.notifyDesktop = func(title, body string) {
		mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
	}
	// A short generated tone, so no sound asset or license is needed. MyGo's
	// audio plays through PulseAudio with an ALSA fallback on Linux. Set the
	// gain before Play: the ramp starts then, not after the first loud frame.
	rate := 44100
	beep := audio.NewSound(rate, 1, alertToneSamples(rate, 0.14))
	var audioErrOnce sync.Once
	a.playAlertSound = func(priceAlert) {
		beep.NewPlayer().SetVolume(0.5).Play()
		if err := audio.Err(); err != nil {
			audioErrOnce.Do(func() {
				a.post(func() { a.notify(lang.F("警报声音不可用：%s", err), "") })
			})
		}
	}
	a.copyText = mygo.Clipboard.WriteText
	a.copyImage = mygo.Clipboard.WriteImage
	a.saveImage = func(name string, png []byte) (string, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: lang.T("保存图表图片"), DefaultPath: name,
			Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
		})
		if err != nil || path == "" {
			return "", err
		}
		return path, os.WriteFile(path, png, 0o644)
	}
	a.saveCSV = func(name string, data []byte) (string, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: lang.T("导出 CSV 数据"), DefaultPath: name,
			Filters: []mygo.FileFilter{{Name: "CSV", Extensions: []string{"csv"}}},
		})
		if err != nil || path == "" {
			return "", err
		}
		return path, os.WriteFile(path, data, 0o644)
	}
	a.saveXLSX = func(name string, data []byte) (string, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: lang.T("导出 Excel 文件"), DefaultPath: name,
			Filters: []mygo.FileFilter{{Name: "Excel", Extensions: []string{"xlsx"}}},
		})
		if err != nil || path == "" {
			return "", err
		}
		return path, os.WriteFile(path, data, 0o644)
	}
	jsonFiles := []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}
	a.syncer.saveFile = func(name string, data []byte) (string, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: lang.T("导出配置"), DefaultPath: name, Filters: jsonFiles})
		if err != nil || path == "" {
			return "", err
		}
		return path, os.WriteFile(path, data, 0o644)
	}
	a.syncer.openFile = func() ([]byte, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: lang.T("导入配置"), Filters: jsonFiles})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		return os.ReadFile(paths[0])
	}
	a.sharing.saveFile = func(name string, data []byte) (string, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: lang.T("导出快照文件"), DefaultPath: name, Filters: jsonFiles})
		if err != nil || path == "" {
			return "", err
		}
		return path, os.WriteFile(path, data, 0o644)
	}
	a.sharing.openFile = func() ([]byte, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: lang.T("导入快照文件"), Filters: jsonFiles})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		return os.ReadFile(paths[0])
	}
	a.syncer.pickDir = func() (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: lang.T("选择同步文件夹"), Directory: true, CreateDirectories: true})
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	}
	// English for those who read no Chinese; Traditional Chinese readers
	// get OpenBar's Simplified, and MyGo's own controls in Traditional.
	mygo.App.SetLanguages("en", "zh-Hans", "zh-Hant")
	a.lang = language{chosen: mygo.App.ChosenLocale, choose: mygo.App.SetLocale}
	mygo.App.OnLocaleChanged(func(tag string) {
		lang.Set(tag)
		a.publishUI()
		a.setMenu()
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		if win != nil {
			win.Show()
			win.Restore()
			win.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		lang.Set(mygo.App.Locale())
		a.setMenu()
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: "OpenBar", Width: 1320, Height: 820, MinWidth: 960, MinHeight: 560, StateKey: "main",
			TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: tabBarHeight,
			TrafficLightPosition: &mygo.Point{X: 13, Y: trafficLightY},
			Content:              ui.View(a.render),
		})
		win.OnClosed(func() {
			activeDiag.info("window.close_requested", "window")
			a.shutdown()
		})
		// F11 and the 工具 menu toggle the real window; the callbacks keep
		// the in-canvas control in step when the OS changes the state (e.g.
		// the compositor's own full-screen shortcut).
		a.toggleFullscreen = func() { win.ToggleFullScreen() }
		win.OnEnterFullScreen(func() { a.post(func() { a.fullscreen = true }) })
		win.OnLeaveFullScreen(func() { a.post(func() { a.fullscreen = false }) })
		a.start()
	})
	activeDiag.info("ui_loop.enter", "app")
	err := mygo.App.Run()
	activeDiag.info("ui_loop.return", "app", "result", diagErrClass(err))
	if err != nil {
		activeDiag.finish("run_error")
		os.Exit(1)
	}
}
