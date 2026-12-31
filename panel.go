package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type panel struct {
	system                         integration
	lang                           *ui.Signal[language]
	pad                            padRuntime
	monitor                        *dashboard
	copilotRegistered, modePending bool
	editingKey                     *ui.Signal[int]
	lastKey                        *ui.Signal[string]
	keyLog                         []string
	panelVisible                   func() bool
	lightEpoch                     int
	sampleCancel                   context.CancelFunc
	sampleFast, displayRequest     bool
	page                           *ui.Signal[string]
	curveSource                    *ui.Signal[int]
	selected                       *ui.Signal[int]
	state                          session
	release                        func()

	reading, locked, sleeping, settingsVisible bool
	source                                     *ui.Signal[hw.Scenario]
	report                                     *ui.Signal[*hw.Report]
	details, light                             *ui.Signal[bool]
	message                                    *ui.Signal[string]
	hide                                       func()
	post                                       func(func())
	copyText                                   func(string)
	cancel                                     context.CancelFunc
	cfg                                        *ui.Signal[settings]
	busy                                       *ui.Signal[bool]
	watcher                                    *ui.Signal[string]
	gesture                                    gesture
	watchCancel                                context.CancelFunc
	admin                                      bool
	configErr                                  error
	running, pending, restored                 bool
	notify                                     func(string)
	updateIcon                                 func()
	openSettings                               func()
	showPanel                                  func()
	systemDark                                 bool
	live                                       settings
}

func newPanel() *panel {
	a := &panel{lang: ui.NewSignal(chinese), editingKey: ui.NewSignal(-1), lastKey: ui.NewSignal(""), page: ui.NewSignal("常规"), curveSource: ui.NewSignal(1), selected: ui.NewSignal(0),
		cfg: ui.NewSignal(defaults()), busy: ui.NewSignal(false), watcher: ui.NewSignal("未连接"), live: defaults(),
		source: ui.NewSignal(hw.Live), report: ui.NewSignal[*hw.Report](nil),
		details: ui.NewSignal(false), light: ui.NewSignal(false), message: ui.NewSignal(""),
	}
	a.system = newIntegration()
	a.monitor = newDashboard(a)
	a.pad = newPadRuntime()
	return a
}

func (a *panel) stop() {
	a.monitor.remember()
	a.diagnose(logStop, 0)
	a.running = false
	a.pad.stop()
	a.syncCopilot()
	a.monitor.stop()
	_ = a.leaveLive()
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
	a.syncPad()
	if a.updateIcon != nil {
		a.updateIcon()
	}
}

func (a *panel) writable() bool {
	return a.admin && a.configErr == nil && a.source.Peek() == hw.Live
}

func (a *panel) scan(s hw.Scenario) { a.read(s, false) }

func (a *panel) read(s hw.Scenario, guard bool) {
	if a.system.working.Peek() && s != a.source.Peek() {
		a.feedback("请等待系统设置完成")
		return
	}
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
		if err := a.leaveLive(); err != nil {
			a.feedback(err.Error())
			return
		}
		a.restored = false
		a.pending = false
		a.monitor.remember()
		a.stopWatch()
		a.modePending = false
		a.pad.stop()
		a.pad.tab.Set("防误触")
		a.pad.levels.Set([2]int{65, 40})
		a.editingKey.Set(-1)
		a.lastKey.Set("")
		a.keyLog = nil
		a.source.Set(s)
		a.system.state.Set(hw.DesktopState{})
		if s == hw.Live {
			a.enterLive(false)
		} else {
			demo := defaults()
			demo.Language = a.lang.Peek()
			a.setConfig(demo)
		}
		a.report.Set(nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.reading = true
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
			a.reading = false
			a.message.Set("")
			a.diagnose(logScan, len(report.Issues))
			previous := a.report.Peek()

			if previous != nil && previous.Online != nil && report.Online != nil && *report.Online != *previous.Online {
				guard = true
			}
			a.report.Set(&report)
			a.changed()
			if !a.writable() {
				a.pending = false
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
				asleep := a.sleeping
				a.worker(func(ctx context.Context, c *control) (string, error) {
					was := c.r.Firmware.Limit
					err := c.reconcile(ctx, boot, restoreCharge)
					if !asleep && c.r.Board != "" && c.r.BIOS != "" {
						err = errors.Join(err, c.update(ctx, time.Now(), restoreCharge))
					}
					if restoreCharge && c.r.Online != nil && *c.r.Online && c.cfg.ShowWatts && err == nil {
						return charger(c.r.Firmware, c.cfg.WeakWatts), nil
					}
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
	if !a.writable() || a.watchCancel != nil {
		return
	}
	r := a.report.Peek()
	if r == nil || r.Firmware.Dialect == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	if !a.cfg.Peek().MiDisabled {
		a.watcher.Set("正在连接")
	}
	go hw.WatchMi(ctx, func(event hw.KeyEvent) {
		a.post(func() {
			if ctx.Err() == nil {
				a.hardwareKey(event)
			}
		})
	})
}

func (a *panel) setConfig(c settings) {
	a.lang.Set(c.Language)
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
	if a.running {
		a.monitor.sync()
		a.syncCopilot()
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
		if err := a.system.store.save(c); err != nil {
			a.feedback("设置保存失败")
			return
		}
	}
	a.setConfig(c)
	if c.MiDisabled != before.MiDisabled || c.HideRate != before.HideRate {
		a.stopWatch()
		a.startWatch()
	}
	if c.Bindings != before.Bindings || c.DoubleMS != before.DoubleMS || c.HoldMS != before.HoldMS {
		a.gesture.reset()
	}
	a.changed()
}

// A live operation owns an immutable snapshot of the selected source.
// While a write is pending, scans cannot replace its result.
func (a *panel) worker(job func(context.Context, *control) (string, error)) {
	if a.busy.Peek() {
		return
	}
	if a.source.Peek() != hw.Live && a.report.Peek() != nil {
		a.simulate(job)
		return
	}
	if !a.writable() {
		return
	}
	r := a.report.Peek()
	if r == nil || r.Source != string(hw.Live) {
		return
	}
	if a.cancel != nil {
		a.cancel()
	}
	a.reading = false
	a.busy.Set(true)
	a.message.Set("正在核对设备状态…")
	c := &control{sys: hw.System{}, state: a.state, io: hw.System{}, save: a.system.store.save, r: *r, cfg: a.cfg.Peek()}
	c.r.Devices = slices.Clone(r.Devices)
	c.state.Light.Samples = slices.Clone(a.state.Light.Samples)
	epoch := a.lightEpoch
	go func() {
		ctx, done := context.WithTimeout(context.Background(), 25*time.Second)
		defer done()
		msg, err := job(ctx, c)
		a.post(func() {
			a.busy.Set(false)
			a.message.Set("")
			if epoch != a.lightEpoch {
				c.state.Light = lightState{}
			}
			alerting := c.state.Alert != ""
			a.publish(c)
			if err != nil {
				a.diagnose(logFailure, 1)
				a.feedback("操作失败 · " + err.Error())
			} else if msg != "" && !alerting {
				a.feedback(msg)
			}
			if a.modePending {
				a.refreshMode()
			} else if a.pending {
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
		if action == "touchpad" {
			a.pad.stop()
		}
		a.worker(func(ctx context.Context, c *control) (string, error) { return c.perform(ctx, action) })
		return
	}
	a.worker(func(ctx context.Context, c *control) (string, error) { return c.perform(ctx, action) })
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
