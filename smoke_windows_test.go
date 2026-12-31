package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

// Opt in on an interactive Windows desktop. App.Run needs the main
// goroutine, so this check cannot run inside a regular Test function.
func TestMain(m *testing.M) {
	path := os.Getenv("XI_SMOKE_CAPTURE")
	if path == "" {
		os.Exit(m.Run())
	}
	var failure error
	mygo.App.WhenReady(func() {
		w, app := startWindow(hw.Classic, true, false)
		app.forward([]string{"--startup"}, func(bool) { failure = fmt.Errorf("second background start opened panel") })
		if w.IsVisible() || app.settingsVisible {
			failure = fmt.Errorf("quiet launch opened a window")
		}
		app.showPanel()
		app.configure(func(c *settings) { c.Language = chinese })
		time.AfterFunc(time.Second, func() {
			mygo.RunOnMain(func() {
				defer mygo.App.Quit()
				if !w.IsVisible() {
					failure = fmt.Errorf("panel did not open")
					return
				}
				data, err := w.CapturePage()
				if err != nil {
					failure = err
					return
				}
				if err = os.WriteFile(path, data, 0600); err != nil {
					failure = err
					return
				}
				w.Close()
				if w.IsVisible() || w.IsDestroyed() {
					failure = fmt.Errorf("closing panel did not minimize to tray")
					return
				}
				app.forward([]string{"--settings"}, func(bool) { failure = fmt.Errorf("shortcut opened panel") })
				if !app.settingsVisible || w.IsVisible() {
					failure = fmt.Errorf("shortcut did not focus settings")
					return
				}
				app.curtain(true, 12)
				app.dispatch("高性能")
				var seen int
				for _, window := range mygo.Windows() {
					if window == w || !window.IsVisible() {
						continue
					}
					name := "settings-windows.png"
					if window.Title() == title+" · 提示" {
						name = "osd-windows.png"
						if window.IsFocused() || !window.IgnoresMouseEvents() {
							failure = fmt.Errorf("overlay took focus or blocked mouse input")
							return
						}
					}
					data, err := window.CapturePage()
					if err != nil {
						failure = err
						return
					}
					if err := os.WriteFile(filepath.Join(filepath.Dir(path), name), data, 0600); err != nil {
						failure = err
						return
					}
					if name == "osd-windows.png" {
						app.showPadLevel("亮度", 65)
						data, err := window.CapturePage()
						if err != nil {
							failure = err
							return
						}
						if err = os.WriteFile(filepath.Join(filepath.Dir(path), "level-windows.png"), data, 0600); err != nil {
							failure = err
							return
						}
					}
					if name == "settings-windows.png" {
						for _, lang := range []language{englishUS, chinese} {
							app.configure(func(c *settings) { c.Language = lang })
							for page, file := range map[string]string{"关于": "about", "常规": "settings", "功能": "features", "性能": "power", "电池": "battery", "屏幕": "screen", "曲线": "curve", "监控": "meters", "按键": "keys", "提示": "osd-settings", "触控板": "touchpad", "滑动": "edges", "按压": "pressure"} {
								if page == "滑动" || page == "按压" {
									app.page.Set("触控板")
									app.configure(func(c *settings) { c.Gestures.Edges = true })
									app.pad.tab.Set(page)
								} else {
									app.pad.tab.Set("防误触")
									app.page.Set(page)
								}

								data, err := window.CapturePage()
								if err != nil {
									failure = err
									return
								}
								if lang == englishUS {
									file += "-en"
								}
								if err = os.WriteFile(filepath.Join(filepath.Dir(path), file+"-windows.png"), data, 0600); err != nil {
									failure = err
									return
								}
							}
						}
					}
					seen++
				}
				if seen != 2 {
					failure = fmt.Errorf("missing settings or overlay")
					return
				}
				d := app.monitor
				d.open()
				for layout, name := range []string{"monitor", "compact", "large"} {
					app.configure(func(c *settings) { c.Meters.Layout = layout })
					data, err := d.window.CapturePage()
					if err != nil {
						failure = err
						return
					}
					if err = os.WriteFile(filepath.Join(filepath.Dir(path), name+"-windows.png"), data, 0600); err != nil {
						failure = err
						return
					}
				}
				app.configure(func(c *settings) { c.Meters.Tray = true })
				d.window.Close()
				if d.icon == nil || d.cancel == nil || d.window.IsVisible() {
					failure = fmt.Errorf("monitor did not keep tray-only sampling")
					return
				}
				app.configure(func(c *settings) { c.Meters.Tray = false })
				if d.cancel != nil || d.icon != nil {
					failure = fmt.Errorf("monitor stayed active without consumers")
				}
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	if failure != nil {
		panic(failure)
	}
}
