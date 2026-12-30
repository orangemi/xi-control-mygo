package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type panel struct {
	source                     *ui.Signal[hw.Scenario]
	report                     *ui.Signal[*hw.Report]
	details, light             *ui.Signal[bool]
	message                    *ui.Signal[string]
	hide                       func()
	post                       func(func())
	copyText                   func(string)
	cancel                     context.CancelFunc
	cfg                        *ui.Signal[settings]
	busy                       *ui.Signal[bool]
	watcher                    *ui.Signal[string]
	gesture                    gesture
	watchCancel                context.CancelFunc
	admin                      bool
	configErr                  error
	running, pending, restored bool
	notify                     func(string)
	updateIcon                 func()
	openSettings               func()
	showPanel                  func()
	systemDark                 bool
	live                       settings
}

func newPanel() *panel {
	return &panel{
		cfg: ui.NewSignal(defaults()), busy: ui.NewSignal(false), watcher: ui.NewSignal("未连接"), live: defaults(),
		source: ui.NewSignal(hw.Live), report: ui.NewSignal[*hw.Report](nil),
		details: ui.NewSignal(false), light: ui.NewSignal(false), message: ui.NewSignal(""),
	}
}

func (a *panel) stop() {
	a.running = false
	if a.cancel != nil {
		a.cancel()
	}
	a.stopWatch()
}
func (a *panel) stopWatch() {
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	a.gesture.reset()
	if a.cfg.Peek().MiDisabled {
		a.watcher.Set("已关闭")
	} else {
		a.watcher.Set("未连接")
	}
}

func (a *panel) feedback(msg string) {
	a.message.Set(msg)
	if a.notify != nil {
		a.notify(msg)
	}
}

func (a *panel) changed() {
	if a.updateIcon != nil {
		a.updateIcon()
	}
}

func (a *panel) writable() bool {
	return a.admin && a.configErr == nil && a.source.Peek() == hw.Live
}

func (a *panel) scan(s hw.Scenario) { a.read(s, false) }
func (a *panel) read(s hw.Scenario, guard bool) {
	if a.busy.Peek() {
		if guard {
			a.pending = true
		}
		return
	}
	if guard {
		a.pending = true
	}
	if a.cancel != nil {
		a.cancel()
	}
	switching := s != a.source.Peek()
	if switching {
		a.pending = false
		a.stopWatch()
		a.source.Set(s)
		if s == hw.Live {
			a.setConfig(a.live)
		} else {
			a.setConfig(defaults())
		}
		a.report.Set(nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.message.Set("正在读取设备信息…")
	go func() {
		query, done := context.WithTimeout(ctx, deadline)
		defer done()
		report := hw.NewReader(s).Read(query)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.message.Set("")
			a.report.Set(&report)
			a.changed()
			if !a.writable() {
				return
			}
			a.startWatch()
			cfg := a.cfg.Peek()
			if guard || !a.restored || a.pending || cfg.Screen.Owned.Instance != "" || cfg.Pad.Owned.Instance != "" {
				boot := !a.restored
				restoreCharge := boot || guard || a.pending
				a.pending = false
				if report.Board != "" && report.BIOS != "" && report.Boot != "" {
					a.restored = true
				}
				a.worker(func(ctx context.Context, c *control) (string, error) {
					was := c.r.Firmware.Limit
					err := c.reconcile(ctx, boot, restoreCharge)
					if was != c.r.Firmware.Limit && err == nil {
						return "已恢复充电上限 · " + c.r.Firmware.LimitLabel(), nil
					}
					return "", err
				})
			}
		})
	}()
}

func (a *panel) startWatch() {
	if !a.writable() || a.watchCancel != nil || a.cfg.Peek().MiDisabled {
		return
	}
	r := a.report.Peek()
	if r == nil || r.Firmware.Dialect == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	a.watcher.Set("正在连接")
	go hw.WatchMi(ctx, func(event string) {
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			switch event {
			case "ready":
				a.watcher.Set("已连接")
			case "offline":
				a.watcher.Set("未连接，稍后重试")
				a.gesture.reset()
			default:
				a.gesture.input(event == "down", a.cfg.Peek(), a.post, a.mi)
			}
		})
	})
}

func (a *panel) mi(action string) {
	if action == "panel" {
		if a.showPanel != nil {
			a.showPanel()
		}
		return
	}
	r := a.report.Peek()
	if r == nil {
		return
	}
	if action == "charge" {
		if r.Firmware.Limit == 100 {
			a.dispatch("保护")
		} else {
			a.dispatch("充满")
		}
		return
	}
	modes := a.cfg.Peek().visible(r, supply(r))
	if len(modes) > 0 {
		a.dispatch(modes[(slices.Index(modes, r.Firmware.Mode)+1)%len(modes)])
	}
}

func (a *panel) setConfig(c settings) {
	a.cfg.Set(c)
	if c.MiDisabled {
		a.watcher.Set("已关闭")
	} else if a.watchCancel == nil {
		a.watcher.Set("未连接")
	}
	a.light.Set(c.Theme == "浅色" || c.Theme == "跟随系统" && !a.systemDark)
	if a.source.Peek() == hw.Live {
		a.live = c
	}
}
func (a *panel) configure(change func(*settings)) {
	if a.busy.Peek() {
		return
	}
	c := a.cfg.Peek()
	before := c
	change(&c)
	if c == before {
		return
	}
	if a.source.Peek() == hw.Live {
		if a.configErr != nil {
			a.feedback("配置无法读取")
			return
		}
		if err := saveSettings(c); err != nil {
			a.feedback("设置保存失败")
			return
		}
	}
	a.setConfig(c)
	if c.MiDisabled != before.MiDisabled {
		if c.MiDisabled {
			a.stopWatch()
		} else {
			a.startWatch()
		}
	}
	if c.DoubleMS != before.DoubleMS || c.HoldMS != before.HoldMS {
		a.gesture.reset()
	}
	a.changed()
}

// A live operation owns an immutable snapshot of the selected source.
// While a write is pending, scans cannot replace its result.
func (a *panel) worker(job func(context.Context, *control) (string, error)) {
	if !a.writable() || a.busy.Peek() {
		return
	}
	r := a.report.Peek()
	if r == nil || r.Source != string(hw.Live) {
		return
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.busy.Set(true)
	a.message.Set("正在核对设备状态…")
	c := &control{io: hw.System{}, save: saveSettings, r: *r, cfg: a.cfg.Peek()}
	c.r.Devices = slices.Clone(r.Devices)
	go func() {
		ctx, done := context.WithTimeout(context.Background(), 25*time.Second)
		defer done()
		msg, err := job(ctx, c)
		a.post(func() {
			a.busy.Set(false)
			a.setConfig(c.cfg)
			a.report.Set(&c.r)
			a.changed()
			a.message.Set("")
			if err != nil {
				a.feedback("操作失败 · " + err.Error())
			} else if msg != "" {
				a.feedback(msg)
			}
			if a.pending {
				a.pending = false
				a.read(hw.Live, true)
			}
		})
	}()
}

func (a *panel) togglePage() {
	a.message.Set("")
	a.details.Set(!a.details.Peek())
}

func (a *panel) dispatch(action string) {
	r := a.report.Peek()
	if r == nil {
		return
	}
	if a.busy.Peek() {
		a.feedback("正在执行上一项操作")
		return
	}
	if r.Source != string(a.source.Peek()) {
		return
	}
	if a.source.Peek() == hw.Live {
		if !a.writable() {
			if a.configErr != nil {
				a.feedback("配置读取失败，已停用硬件控制")
				return
			}
			a.feedback("以管理员身份运行后可控制硬件")
			return
		}
		a.worker(func(ctx context.Context, c *control) (string, error) { return c.perform(ctx, action) })
		return
	}
	next := *r
	msg := ""
	switch action {
	case "touchscreen", "touchpad":
		i, state := r.PhysicalIndex(action)
		if state != hw.OK {
			a.feedback(state.String())
			return
		}
		next.Devices = slices.Clone(r.Devices)
		if next.Devices[i].Problem == 22 {
			next.Devices[i].Problem = 0
		} else {
			next.Devices[i].Problem = 22
		}
		msg = deviceName(action) + next.DeviceStatus(action)
	case "保护", "充满":
		if next.Firmware.LimitState != hw.OK {
			a.feedback("充电上限 · " + next.Firmware.LimitLabel())
			return
		}
		next.Firmware.Limit = a.cfg.Peek().Threshold
		if action == "充满" {
			next.Firmware.Limit = 100
		}
		msg = "充电上限 · " + next.Firmware.LimitLabel()
	default:
		if next.Firmware.ModeState != hw.OK {
			a.feedback("性能模式 · " + next.Firmware.ModeLabel())
			return
		}
		next.Firmware.Mode = action
		msg = "性能模式 · " + action
	}
	a.report.Set(&next)
	a.changed()
	a.feedback("模拟 · " + msg)
}

func (a *panel) hint(r *hw.Report) string {
	if a.configErr != nil && a.source.Get() == hw.Live {
		return "配置读取失败，已停用硬件控制"
	}
	if msg := a.message.Get(); msg != "" {
		return msg
	}
	if a.source.Get() == hw.Live {
		if !a.admin {
			return "当前只读 · 退出后以管理员身份运行可控制设备"
		}
		return fmt.Sprintf("%s  ·  %s  ·  Mi 键%s", r.Board, r.Battery(), a.watcher.Get())
	}
	return "模拟设备  ·  " + r.Board + "  ·  所有操作仅在内存中生效"
}
