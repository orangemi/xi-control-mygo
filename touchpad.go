package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type padSettings struct {
	hw.PadOptions
	ShowLevel bool
	Launch    hw.LaunchTarget
}

func defaultPadSettings() padSettings {
	return padSettings{PadOptions: hw.PadOptions{StripMM: 12, Swipes: 2, PulseMS: 50, Pulses: true, Heavy: "无动作"}, ShowLevel: true}
}
func (c padSettings) valid() bool {
	return slices.Contains(curtainSizes, c.StripMM) && c.Swipes >= 1 && c.Swipes <= 3 && slices.Contains([]int{50, 100, 250}, c.PulseMS) && (slices.Contains(actions, c.Heavy) || hw.MouseAction(c.Heavy))
}

type padRuntime struct {
	tab     *ui.Signal[string]
	levels  *ui.Signal[[2]int]
	status  *ui.Signal[string]
	cancel  context.CancelFunc
	device  hw.Device
	options hw.PadOptions
}

func newPadRuntime() padRuntime {
	return padRuntime{tab: ui.NewSignal("防误触"), levels: ui.NewSignal([2]int{65, 40}), status: ui.NewSignal("")}
}
func (p *padRuntime) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.status.Set("")
}
func padDevice(r *hw.Report) (hw.Device, bool) {
	if r == nil {
		return hw.Device{}, false
	}
	i, st := r.PhysicalIndex("touchpad")
	if st != hw.OK || r.Devices[i].Problem != 0 || r.Devices[i].Instance == "" {
		return hw.Device{}, false
	}
	return r.Devices[i], true
}
func (c padSettings) effective(info hw.PadInfo) hw.PadOptions {
	opt := c.PadOptions
	if !info.Raw {
		opt.Edges = false
	}
	if !info.Haptic {
		opt.Pulses = false
	}
	if !info.Pressure || !info.Raw || !info.Haptic || opt.Heavy == "无动作" {
		opt.Heavy = ""
	}
	return opt
}
func (a *panel) syncPad() {
	p := &a.pad
	r := a.report.Peek()
	d, ok := padDevice(r)
	cfg := a.cfg.Peek()
	if !a.running || !a.writable() || a.sleeping || a.locked || cfg.Pad.Hidden || !ok || r.Source != string(hw.Live) {
		p.stop()
		return
	}
	opt := cfg.Gestures.effective(r.Touchpad)
	if !cfg.allowsAction(opt.Heavy) {
		opt.Heavy = ""
	}
	if !opt.Edges && opt.Heavy == "" {
		p.stop()
		return
	}
	if p.cancel != nil && p.device == d && p.options == opt {
		return
	}
	p.stop()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.device, p.options = cancel, d, opt
	p.status.Set("监听中")
	go func() {
		err := hw.WatchPad(ctx, d, opt, func(step hw.PadStep, err error) {
			a.post(func() {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					p.status.Set(err.Error())
					return
				}
				if step.Heavy {
					a.heavyPress()
					return
				}
				a.showPadLevel(step.Axis, step.Level)
			})
		})
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			p.cancel = nil
			if err != nil {
				p.status.Set("监听失败 · " + err.Error())
			}
		})
	}()
}
func (a *panel) showPadLevel(axis string, level int) {
	pair := a.pad.levels.Peek()
	if axis == "音量" {
		pair[1] = level
	} else {
		pair[0] = level
	}
	a.pad.levels.Set(pair)
	if a.cfg.Peek().Gestures.ShowLevel && a.notify != nil {
		prefix := ""
		if a.source.Peek() != hw.Live {
			prefix = "模拟 · "
		}
		a.notify(fmt.Sprintf("%s%s · %d%%", prefix, axis, level))
	}
}
func (a *panel) heavyPress() {
	cfg := a.cfg.Peek().Gestures
	if hw.MouseAction(cfg.Heavy) {
		if a.source.Peek() != hw.Live {
			a.feedback("模拟 · " + cfg.Heavy)
		}
		return
	}
	a.runAction(cfg.Heavy, cfg.Launch)
}

func demoForce() hw.Force { return hw.Force{Vibration: 80, Pressure: 125, Slide: 80, Heavy: 2} }
func (a *panel) forceSettings(d hw.Device) hw.Force {
	if a.state.ForceDevice == d.Instance {
		return a.state.Force
	}
	if a.source.Peek() != hw.Live {
		return demoForce()
	}
	return hw.Force{}
}
func (a *panel) readForce() {
	if !a.writable() {
		a.feedback("请以管理员身份读取振感设置")
		return
	}
	a.worker(func(ctx context.Context, c *control) (string, error) {
		d, ok := padDevice(&c.r)
		if !ok || !c.r.Touchpad.Haptic {
			return "", hw.ErrChanged
		}
		c.state.ForceDevice = ""
		f, err := hw.ReadForce(ctx, d)
		if err != nil {
			return "", err
		}
		c.state.ForceDevice = d.Instance
		c.state.Force = f
		return "已读取触控板设置", nil
	})
}

func (a *panel) changeForce(field hw.ForceField, level int, action string) {
	if a.source.Peek() == hw.Live && !a.writable() {
		a.feedback("请以管理员身份调整触控板")
		return
	}
	a.worker(func(ctx context.Context, c *control) (string, error) {
		d, ok := padDevice(&c.r)
		if !ok || !c.r.Touchpad.Haptic || c.cfg.Pad.Hidden {
			return "", hw.ErrChanged
		}
		live := c.r.Source == string(hw.Live)
		if c.state.ForceDevice != d.Instance {
			if live {
				return "", errors.New("请先读取振感设置")
			}
			c.state.Force = demoForce()
			c.state.ForceDevice = d.Instance
		}
		previous := c.state.Force.Value(field)
		if field == hw.HeavyFeedback {
			if !c.r.Touchpad.Pressure || !c.r.Touchpad.Raw {
				return "", hw.ErrChanged
			}
			if action == "无动作" {
				level = 2
			} else {
				level = 1
			}
		}
		if live && previous != level {
			if err := hw.SetForce(ctx, d, field, previous, level); err != nil {
				c.state.ForceDevice = ""
				return "", err
			}
		}
		c.state.Force.Put(field, level)
		if field == hw.HeavyFeedback {
			old := c.cfg.Gestures.Heavy
			c.cfg.Gestures.Heavy = action
			if err := c.persist(); err != nil {
				c.cfg.Gestures.Heavy = old
				if live && previous != level {
					undo := hw.SetForce(ctx, d, field, level, previous)
					if undo != nil {
						c.state.ForceDevice = ""
					} else {
						c.state.Force.Heavy = previous
					}
					return "", errors.Join(err, undo)
				}
				return "", err
			}
			return "触控板重按 · " + action, nil
		}
		return "触控板 · 已确认新设置", nil
	})
}
