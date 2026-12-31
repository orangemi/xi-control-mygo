package main

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

// The simulator uses the same policy code without access to a Windows writer.
type simulation struct{}

func (simulation) SetCurtain(_ context.Context, _ hw.Device, _, want hw.CurtainValue) (hw.CurtainValue, error) {
	return want, nil
}

func (simulation) SetRate(hw.Display, int) error                 { return nil }
func (simulation) SetBrightness(context.Context, int, int) error { return nil }
func (simulation) SetOverlay(bool, hw.Policy, string) error      { return nil }
func (simulation) SetLid(string, int, int) error                 { return nil }
func (simulation) ScreenOff() error                              { return nil }
func (simulation) Firmware(_ context.Context, f hw.Firmware, mode string, limit int) (hw.Firmware, error) {
	if mode != "" {
		f.Mode = mode
	} else {
		f.Limit = limit
	}
	return f, nil
}
func (simulation) Toggle(_ context.Context, d hw.Device, enable, persistent bool) (hw.Device, error) {
	d.Problem = 22
	if enable {
		d.Problem = 0
	}
	return d, nil
}

func (a *panel) temporary() *control {
	c := &control{cfg: a.cfg.Peek(), r: *a.report.Peek(), state: a.state, sys: simulation{}, io: simulation{}, save: func(settings) error { return nil }}
	c.r.Devices = append([]hw.Device(nil), c.r.Devices...)
	return c
}
func (a *panel) simulate(job func(context.Context, *control) (string, error)) {
	c := a.temporary()
	msg, err := job(context.Background(), c)
	if err != nil {
		a.feedback("模拟 · " + err.Error())
		return
	}
	alerting := c.state.Alert != ""
	a.publish(c)
	if msg != "" && !alerting {
		a.feedback("模拟 · " + msg)
	}
}

func (a *panel) publish(c *control) {
	a.state = c.state
	a.setConfig(c.cfg)
	a.report.Set(&c.r)
	a.changed()
	a.applyWake()
	if msg := a.state.Alert; msg != "" {
		a.state.Alert = ""
		if !a.writable() {
			a.feedback("模拟 · " + msg)
			return
		}
		a.feedback(msg)
		travel := c.cfg.Traveling
		sound := c.cfg.SoftSound
		path := ""
		if travel {
			sound = c.cfg.TravelSound
			if a.locked {
				sound = c.cfg.LockSound
			}
			path = c.cfg.SoundFile
		}
		if !a.locked || !travel || c.cfg.LockToast {
			notice := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: a.lang.Peek().tr(msg), Silent: true})
			if err := notice.Show(); err != nil {
				a.message.Set(msg + " · 系统通知不可用")
			}
		}
		if sound {
			if err := hw.PlayAlert(path); err != nil {
				a.message.Set(err.Error())
			}
		}
	}
}

func (a *panel) applyWake() {
	if a.release != nil && a.state.Awake && a.displayRequest == !a.cfg.Peek().AllowDark {
		return
	}
	if a.release != nil {
		a.release()
		a.release = nil
	}
	if a.writable() && a.state.Awake && a.running {
		a.displayRequest = !a.cfg.Peek().AllowDark
		a.release = mygo.Power.KeepAwake(title, a.displayRequest)
	}
}
func (a *panel) leaveLive() error {
	a.stopSamples()
	if a.release != nil {
		a.release()
		a.release = nil
	}
	cfg := a.cfg.Peek()
	if a.writable() && cfg.Lid.Plan != "" && a.restored {
		c := control{sys: hw.System{}, cfg: cfg, save: a.system.store.save, r: hw.Report{Source: "live"}}
		if err := c.wake(false); err != nil {
			a.state.Awake = false
			return err
		}
		a.setConfig(c.cfg)
	}
	a.state = session{}
	return nil
}

func (c *control) update(ctx context.Context, now time.Time, powerEvent bool) error {
	var err error
	if powerEvent || c.cfg.HoldRate {
		err = c.rate(false)
	}
	return errors.Join(err, c.light(ctx, now, powerEvent), c.alerts(now))
}

func (a *panel) stopSamples() {
	if a.sampleCancel != nil {
		a.sampleCancel()
		a.sampleCancel = nil
	}
}
func (a *panel) sample() {
	cfg := a.cfg.Peek()
	fast := cfg.AutoLight || cfg.Cap || cfg.Remember || cfg.HoldRate || a.settingsVisible && (a.page.Peek() == "屏幕" || a.page.Peek() == "曲线")
	needed := fast || cfg.Traveling || cfg.SoftAlert || a.settingsVisible && a.page.Peek() == "电池"
	if a.source.Peek() != hw.Live || !needed || a.sleeping || a.report.Peek() == nil {
		a.stopSamples()
		return
	}
	if a.sampleCancel != nil && fast == a.sampleFast {
		return
	}
	a.stopSamples()
	ctx, cancel := context.WithCancel(context.Background())
	a.sampleCancel = cancel
	a.sampleFast = fast
	go func() {
		hw.Samples(ctx, fast, func(m hw.Sample) {
			a.post(func() {
				if ctx.Err() != nil || a.busy.Peek() || a.reading || a.pending || a.sleeping {
					return
				}
				r := *a.report.Peek()
				if r.Online == nil || *r.Online == mygo.Power.IsOnBattery() {
					return
				}
				if m.Percent != nil && *m.Percent >= 0 && *m.Percent <= 100 {
					r.Percent = m.Percent
				}
				r.BatteryMW = m.BatteryMW
				if fast {
					r.Bright, r.Lux, r.Display = m.Bright, m.Lux, m.Display
					if m.Adaptive != nil {
						r.Policy.Adaptive = m.Adaptive
					}
				}
				a.report.Set(&r)
				if !a.writable() {
					return
				}
				v := a.cfg.Peek()
				if !v.Traveling && !v.SoftAlert && !v.HoldRate && !v.AutoLight && !v.Remember && !v.Cap {
					return
				}
				a.worker(func(job context.Context, c *control) (string, error) {
					return "", c.update(job, time.Now(), false)
				})
			})
		})
		a.post(func() {
			if ctx.Err() == nil {
				a.stopSamples()
			}
		})
	}()
}

func (a *panel) policy(change func(*settings)) {
	if a.source.Peek() == hw.Live && !a.writable() {
		a.feedback("请以管理员身份启用自动控制")
		return
	}
	before := a.cfg.Peek()
	a.configure(change)
	after := a.cfg.Peek()
	if before == after {
		return
	}
	if before.AllowDark != after.AllowDark {
		a.applyWake()
	}
	if before.SoftAlert != after.SoftAlert || before.SoftLimit != after.SoftLimit {
		a.state.Reminders = 0
		a.state.Next = time.Time{}
	}
	if a.report.Peek() == nil {
		return
	}
	syncPower := before.SyncPower != after.SyncPower
	rate := after.HoldRate && !before.HoldRate || before.Rates != after.Rates && (after.AutoRate || after.HoldRate)
	light := before.AutoLight != after.AutoLight || before.Remember != after.Remember || before.Cap != after.Cap || before.Caps != after.Caps
	if syncPower || rate || light {
		a.worker(func(ctx context.Context, c *control) (string, error) {
			var issues []error
			if syncPower {
				issues = append(issues, c.syncOverlay())
			}
			if rate {
				issues = append(issues, c.rate(false))
			}
			if light {
				issues = append(issues, c.light(ctx, time.Now(), true))
			}
			return "", errors.Join(issues...)
		})
	}
}
