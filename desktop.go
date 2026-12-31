package main

import (
	"flag"
	"fmt"
	"slices"

	"time"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func currentDisplay() mygo.Display {
	return mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
}

func (a *panel) item(label string, run func()) *mygo.MenuItem {
	return &mygo.MenuItem{Label: a.lang.Peek().tr(label), Click: func(*mygo.MenuItem, *mygo.Window) { run() }}
}
func (a *panel) menu(show func(bool)) *mygo.Menu {
	items := []*mygo.MenuItem{a.item("快速设置", func() { show(false) }), a.item("监视器", a.monitor.open)}
	if r := a.report.Peek(); r != nil {
		cfg := a.cfg.Peek()
		f := r.Firmware
		label := "性能模式 · " + f.ModeLabel()
		if a.source.Peek() != hw.Live {
			label = "模拟 · " + label
		}
		modes := &mygo.MenuItem{Label: a.lang.Peek().tr(label)}
		for _, mode := range cfg.visible(r, supply(r)) {
			modes.Submenu = append(modes.Submenu, a.item(mode, func() { a.dispatch(mode) }))
		}
		items = append(items, modes, a.item(fmt.Sprintf("充电保护 · %d%%", cfg.Threshold), func() { a.dispatch("保护") }), a.item("充满 · 100%", func() { a.dispatch("充满") }))
		items = append(items, a.item("出行充电", func() { a.dispatch("出行") }))
		if !cfg.HideAwake {
			items = append(items, a.item("保持唤醒", func() { a.dispatch("唤醒") }))
		}
		items = append(items, a.item("关闭屏幕", func() { a.dispatch("熄屏") }))
		if !cfg.HideRate {
			items = append(items, a.item("自动刷新率", func() { a.dispatch("自动刷新率") }), a.item("轮换刷新率", func() { a.dispatch("轮换") }))
		}
		for _, kind := range []string{"touchscreen", "touchpad"} {
			if cfg.showDevice(r, kind) {
				items = append(items, a.item(deviceName(kind)+" · "+r.DeviceStatus(kind), func() { a.dispatch(kind) }))
			}
		}
	}
	items = append(items, mygo.Separator(), a.item("硬件报告", func() { show(true) }), a.item("刷新检测", func() { a.scan(a.source.Peek()) }), a.item("设置", a.openSettings), mygo.Separator(), &mygo.MenuItem{Label: a.lang.Peek().tr("退出"), Role: mygo.RoleQuit})
	return mygo.NewMenu(items)
}

func (a *panel) desktop(tray *mygo.Tray, show func(bool)) {
	var preferences *mygo.Window
	a.openSettings = func() {
		if preferences == nil {
			preferences = mygo.NewWindow(mygo.WindowOptions{Title: title + a.lang.Peek().tr(" · 设置"), Width: settingsWidth, Height: settingsHeight, Hidden: true, DisableResize: true, DisableMaximize: true, Content: ui.View(a.settingsView)})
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
		lang := a.lang.Peek()
		if preferences != nil {
			preferences.SetTitle(title + lang.tr(" · 设置"))
		}
		r := a.report.Peek()
		if r == nil {
			return
		}
		tray.SetIcon(modeIcon(r.Firmware.Mode, tray.Dark()), false)
		tray.SetToolTip(lang.tr(title + " " + version + " · " + a.source.Peek().Label() + " · " + r.Firmware.ModeLabel() + " · " + r.Firmware.LimitLabel()))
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
	mygo.App.OnSecondInstance(func(args []string, _ string) { a.forward(args, show) })
	stopOSD := a.overlay()
	stopPower := a.powerEvents()
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.busy.Peek() || a.system.working.Peek() {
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
	lockOff := mygo.Power.OnLockScreen(func() { a.locked = true; a.pad.stop(); a.gesture.reset(); reset() })
	unlockOff := mygo.Power.OnUnlockScreen(func() { a.locked = false; a.syncPad(); reset() })
	suspendOff := mygo.Power.OnSuspend(func() {
		a.sleeping = true
		a.pad.stop()
		a.syncCopilot()
		a.monitor.stop()
		a.stopSamples()
		reset()
		a.stopWatch()
	})
	off := mygo.Power.OnResume(func() {
		a.sleeping = false
		a.syncCopilot()
		a.monitor.sync()
		reset()
		a.stopWatch()
		refresh()
	})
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
						if a.source.Peek() == hw.Live {
							a.feedback(powerStatus(a.report.Peek(), now))
						}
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

// Only explicit simulator launches may switch the active data source.
// A forwarded --source live never enables controls or changes privileges.
func (a *panel) forward(args []string, show func(bool)) {
	flags := flag.NewFlagSet(title, flag.ContinueOnError)
	source := flags.String("source", "", "")
	quiet := flags.Bool("startup", false, "")
	settings := flags.Bool("settings", false, "")
	if flags.Parse(args) != nil || *quiet {
		return
	}
	sc := hw.Scenario(*source)
	if sc != hw.Live && slices.Contains(hw.Scenarios, sc) {
		if a.busy.Peek() || a.system.working.Peek() {
			a.feedback("操作进行中，请稍后切换模拟设备")
			return
		}
		a.scan(sc)
		if !*settings {
			show(false)
			return
		}
	}
	a.openSettings()
}
