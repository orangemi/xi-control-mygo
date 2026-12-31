package main

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type integration struct {
	store              profile
	user               hw.DesktopUser
	state              *ui.Signal[hw.DesktopState]
	working, logFailed *ui.Signal[bool]
}

func newIntegration() integration {
	return integration{state: ui.NewSignal(hw.DesktopState{}), working: ui.NewSignal(false), logFailed: ui.NewSignal(false)}
}

func (a *panel) enterLive(quiet bool) {
	sys := &a.system
	user, err := hw.InteractiveProfile()
	sys.user = user
	sys.store = profile{}
	a.live = defaults()
	if err == nil {
		if user.Light != nil {
			a.systemDark = !*user.Light
		}
		exe, exeErr := os.Executable()
		if user.DifferentUser {
			// Do not elevate settings or recovery actions from a different account.
			err = os.ErrPermission
		} else if exeErr != nil {
			err = exeErr
		} else {
			sys.store = selectProfile(user.Roaming, filepath.Dir(exe))
			a.live, err = sys.store.load()
		}
	}
	a.configErr = err
	a.setConfig(a.live)
	if err != nil {
		sys.state.Set(hw.DesktopState{LoginFailed: true, ShortcutFailed: true})
		return
	}
	a.diagnose(logStart, 0)
	if sys.store.Fallback {
		a.diagnose(logFallback, 0)
	}
	if !quiet && !a.live.Welcomed {
		notice := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: a.live.Language.tr("应用常驻系统托盘。点此打开设置，可添加开始菜单快捷方式。"), Silent: true})
		notice.OnClick(func() {
			if a.running {
				a.page.Set("常规")
				a.openSettings()
			}
		})
		if notice.Show() == nil {
			a.configure(func(v *settings) { v.Welcomed = true })
		}
	}
	a.desktopAction(hw.Repair)
}

func (a *panel) diagnose(event diagnosticEvent, count int) {
	if a.source.Peek() != hw.Live || !a.live.Diagnostics || a.configErr != nil {
		return
	}
	a.system.logFailed.Set(a.system.store.appendEvent(event, count) != nil)
}

func (a *panel) desktopAction(action hw.DesktopAction) {
	sys := &a.system
	if sys.working.Peek() {
		return
	}
	if a.source.Peek() != hw.Live {
		state := sys.state.Peek()
		switch action {
		case hw.AddLogin, hw.RemoveLogin:
			state.Login = action == hw.AddLogin
		case hw.AddShortcut, hw.RemoveShortcut:
			state.Shortcut = action == hw.AddShortcut
		}
		sys.state.Set(state)
		a.feedback("模拟 · 仅本次有效")
		return
	}
	if a.configErr != nil {
		a.feedback("配置无法读取")
		return
	}
	sys.working.Set(true)
	user := sys.user
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		state, err := hw.ApplyDesktop(ctx, user, action)
		a.post(func() {
			sys.working.Set(false)
			if !a.running {
				return
			}
			if err != nil {
				state.LoginFailed = true
				state.ShortcutFailed = true
			}
			sys.state.Set(state)
			if !confirmed(state, action) {
				a.diagnose(logShellFailure, 1)
				a.feedback("系统设置未确认，请核对权限或同名项目")
			} else if action != hw.Repair && action != hw.Inspect {
				a.diagnose(logShell, 0)
				a.feedback("系统设置已确认")
			}
		})
	}()
}

func confirmed(state hw.DesktopState, action hw.DesktopAction) bool {
	switch action {
	case hw.AddLogin, hw.RemoveLogin:
		return !state.LoginFailed && !state.LoginConflict && state.Login == (action == hw.AddLogin)
	case hw.AddShortcut, hw.RemoveShortcut:
		return !state.ShortcutFailed && !state.ShortcutConflict && state.Shortcut == (action == hw.AddShortcut)
	}
	return true
}
