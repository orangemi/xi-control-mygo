package main

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func currentDisplay() mygo.Display {
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
}

func item(label string, run func()) *mygo.MenuItem {
	return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { run() }}
}
func (a *panel) menu(show func(bool)) *mygo.Menu {
	items := []*mygo.MenuItem{item("快速设置", func() { show(false) }), item("监视器", a.monitor.open)}
	if r := a.report.Peek(); r != nil {
		cfg := a.cfg.Peek()
		f := r.Firmware
		label := "性能模式 · " + f.ModeLabel()
		if a.source.Peek() != hw.Live {
			label = "模拟 · " + label
		}
		modes := &mygo.MenuItem{Label: label}
		for _, mode := range cfg.visible(r, supply(r)) {
			modes.Submenu = append(modes.Submenu, item(mode, func() { a.dispatch(mode) }))
		}
		items = append(items, modes, item(fmt.Sprintf("充电保护 · %d%%", cfg.Threshold), func() { a.dispatch("保护") }), item("充满 · 100%", func() { a.dispatch("充满") }))
		items = append(items, item("出行充电", func() { a.dispatch("出行") }))
		if !cfg.HideAwake {
			items = append(items, item("保持唤醒", func() { a.dispatch("唤醒") }))
		}
		items = append(items, item("关闭屏幕", func() { a.dispatch("熄屏") }))
		if !cfg.HideRate {
			items = append(items, item("自动刷新率", func() { a.dispatch("自动刷新率") }), item("轮换刷新率", func() { a.dispatch("轮换") }))
		}
		for _, kind := range []string{"touchscreen", "touchpad"} {
			if cfg.showDevice(r, kind) {
				items = append(items, item(deviceName(kind)+" · "+r.DeviceStatus(kind), func() { a.dispatch(kind) }))
			}
		}
	}
	items = append(items, mygo.Separator(), item("硬件报告", func() { show(true) }), item("刷新检测", func() { a.scan(a.source.Peek()) }), item("设置", a.openSettings), mygo.Separator(), &mygo.MenuItem{Label: "退出", Role: mygo.RoleQuit})
	return mygo.NewMenu(items)
}

func (a *panel) desktop(tray *mygo.Tray, show func(bool)) {
	var preferences *mygo.Window
	a.openSettings = func() {
		if preferences == nil {
			preferences = mygo.NewWindow(mygo.WindowOptions{Title: title + " · 设置", Width: settingsWidth, Height: settingsHeight, Hidden: true, DisableResize: true, DisableMaximize: true, Content: ui.View(a.settingsView)})
			preferences.SetIcon(trayIcon())
			preferences.OnClose(func(e *mygo.CloseEvent) {
				if !e.Quitting {
					e.PreventDefault()
					preferences.Hide()
					a.settingsVisible = false
				}
			})
		}
		if preferences.IsMinimized() {
			preferences.Restore()
		}
		a.settingsVisible = true
		preferences.Show()
		preferences.Focus()
	}
	a.updateIcon = func() {
		r := a.report.Peek()
		if r == nil {
			return
		}
		tray.SetIcon(modeIcon(r.Firmware.Mode, tray.Dark()), false)
		tray.SetToolTip(title + " " + version + " · " + a.source.Peek().Label() + " · " + r.Firmware.ModeLabel() + " · " + r.Firmware.LimitLabel())
	}
	tray.OnAppearanceChange(a.changed)
	tray.OnRightClick(func() {
		tray.SetMenu(a.menu(show))
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	mygo.Theme.OnUpdated(func() {
		a.systemDark = mygo.Theme.IsDark()
		a.setConfig(a.cfg.Peek())
	})
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		// A new simulator launch may take the running app out of live mode.
		// Never let a forwarded command line enable hardware control.
		flags := flag.NewFlagSet(title, flag.ContinueOnError)
		source := flags.String("source", "", "")
		if flags.Parse(args) == nil {
			sc := hw.Scenario(*source)
			if sc != hw.Live && slices.Contains(hw.Scenarios, sc) {
				if a.busy.Peek() {
					a.feedback("操作进行中，请稍后切换模拟设备")
					return
				}
				a.scan(sc)
			}
		}
		show(false)
	})
	stopOSD := a.overlay()
	stopPower := a.powerEvents()
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.busy.Peek() {
			e.PreventDefault()
			a.feedback("操作进行中，请稍后退出")
			return
		}
		if err := a.leaveLive(); err != nil {
			a.feedback("恢复合盖策略失败，已保留恢复记录")
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.stop(); stopPower(); stopOSD(); tray.Destroy() })
}

func (a *panel) overlay() func() {
	const w, h = 384, 60
	var osd *mygo.Window
	var timer *time.Timer
	var seq int
	text := ui.NewSignal("")
	a.notify = func(msg string) {
		if osd == nil {
			osd = mygo.NewWindow(mygo.WindowOptions{
				Title: title + " · 提示", Width: w, Height: h, Hidden: true, Frameless: true, Transparent: true,
				DisableShadow: true, AlwaysOnTop: true, SkipTaskbar: true, DisableFocus: true, IgnoreMouseEvents: true,
				Content: ui.View(func() {
					ui.Current().Root().Style(s.Background(s.Transparent))
					ui.Dynamic(func() {
						p := dark
						if a.light.Get() {
							p = bright
						}
						row().Style(s.Background(p.card), s.Radius(16), s.PaddingX(18), s.Height(h), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
							msg := text.Get()
							icon := "智能"
							switch {
							case strings.Contains(msg, "失败"):
								icon = "错误"
							case strings.Contains(msg, "触摸屏"):
								icon = "touchscreen"
							case strings.Contains(msg, "触控板"):
								icon = "touchpad"
							case strings.Contains(msg, "充电"):
								icon = "电池"
							default:
								if r := a.report.Get(); r != nil && r.Firmware.Mode != "" {
									icon = r.Firmware.Mode
								}
							}
							ui.Image(icons[icon]).Style(s.Width(30), s.Height(30))
							ui.Text(msg).Style(s.TextColor(p.text), s.FontSize(14), s.Shrink(1))
						})
					})
				}),
			})
		}
		text.Set(msg)
		wa := currentDisplay().WorkArea
		osd.SetPosition(wa.X+(wa.Width-w)/2, wa.Y+wa.Height-h-56)
		osd.ShowInactive()
		if timer != nil {
			timer.Stop()
		}
		seq++
		id := seq
		timer = time.AfterFunc(time.Duration(a.cfg.Peek().OSDMS)*time.Millisecond, func() {
			a.post(func() {
				if id == seq && a.running {
					osd.Hide()
				}
			})
		})
	}
	return func() {
		if timer != nil {
			timer.Stop()
		}
	}
}

// MyGo exposes a resume event but only a query for AC status. Poll that
// cheap Windows flag and run a full scan only after the transition settles.
func (a *panel) powerEvents() func() {
	var timer *time.Timer
	refresh := func() {
		if timer != nil {
			timer.Stop()
		}
		if a.source.Peek() != hw.Live {
			return
		}
		timer = time.AfterFunc(1500*time.Millisecond, func() {
			a.post(func() {
				if a.running && a.source.Peek() == hw.Live {
					a.read(hw.Live, true)
				}
			})
		})
	}
	reset := func() { a.lightEpoch++; a.state.Light = lightState{} }
	lockOff := mygo.Power.OnLockScreen(func() { a.locked = true; reset() })
	unlockOff := mygo.Power.OnUnlockScreen(func() { a.locked = false; reset() })
	suspendOff := mygo.Power.OnSuspend(func() { a.sleeping = true; a.monitor.stop(); a.stopSamples(); reset(); a.stopWatch() })
	off := mygo.Power.OnResume(func() { a.sleeping = false; a.monitor.sync(); reset(); a.stopWatch(); refresh() })
	last := mygo.Power.IsOnBattery()
	ticker := time.NewTicker(2 * time.Second)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.post(func() {
					if !a.running {
						return
					}
					if now := mygo.Power.IsOnBattery(); now != last {
						last = now
						reset()
						refresh()
					} else {
						a.sample()
					}
				})
			}
		}
	}()
	return func() {
		off()
		suspendOff()
		lockOff()
		unlockOff()
		ticker.Stop()
		close(done)
		if timer != nil {
			timer.Stop()
		}
	}
}
