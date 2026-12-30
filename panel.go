package main

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type panel struct {
	source         *ui.Signal[hw.Scenario]
	report         *ui.Signal[*hw.Report]
	details, light *ui.Signal[bool]
	message        *ui.Signal[string]
	hide           func()
	post           func(func())
	copyText       func(string)
	cancel         context.CancelFunc
}

func newPanel() *panel {
	return &panel{
		source: ui.NewSignal(hw.Live), report: ui.NewSignal[*hw.Report](nil),
		details: ui.NewSignal(false), light: ui.NewSignal(false), message: ui.NewSignal(""),
	}
}
func (a *panel) stop() {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *panel) scan(s hw.Scenario) {
	a.stop()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.source.Set(s)
	a.report.Set(nil)
	a.message.Set("")
	go func() {
		query, done := context.WithTimeout(ctx, deadline)
		defer done()
		report := hw.NewReader(s).Read(query)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			// A user may have switched to a simulator while WMI was busy.
			if ctx.Err() == nil {
				a.report.Set(&report)
			}
		})
	}()
}

func (a *panel) togglePage() {
	a.message.Set("")
	a.details.Set(!a.details.Peek())
}

// The only mutable controls are previews over a copy of a simulated
// snapshot. Live snapshots have no commands or path to firmware writes.
func (a *panel) preview(action string) {
	r := a.report.Peek()
	if r == nil {
		return
	}
	if a.source.Peek() == hw.Live || r.Source == string(hw.Live) {
		a.message.Set("本机仅供读取。选择下方模拟场景即可体验切换。")
		return
	}
	next := *r
	msg := ""
	switch action {
	case "touchscreen", "touchpad":
		i, state := r.PhysicalIndex(action)
		if state != hw.OK {
			a.message.Set(state.String())
			return
		}
		next.Devices = append([]hw.Device(nil), r.Devices...)
		switch next.Devices[i].Problem {
		case 0:
			next.Devices[i].Problem = 22
		case 22:
			next.Devices[i].Problem = 0
		default:
			a.message.Set(next.Devices[i].Status())
			return
		}
		msg = map[string]string{"touchscreen": "触摸屏", "touchpad": "触控板"}[action] + next.DeviceStatus(action)
	case "保护", "充满":
		if next.Firmware.LimitState != hw.OK {
			a.message.Set("充电上限 · " + next.Firmware.LimitLabel())
			return
		}
		next.Firmware.Limit = 80
		if action == "充满" {
			next.Firmware.Limit = 100
		}
		msg = "充电上限 " + next.Firmware.LimitLabel()
	default:
		if next.Firmware.ModeState != hw.OK {
			a.message.Set("性能模式 · " + next.Firmware.ModeLabel())
			return
		}
		next.Firmware.Mode = action
		msg = "性能模式 · " + action
	}
	a.report.Set(&next)
	a.message.Set("模拟 · " + msg)
}

func (a *panel) hint(r *hw.Report) string {
	if msg := a.message.Get(); msg != "" {
		return msg
	}
	if r == nil {
		return "正在读取设备信息…"
	}
	if a.source.Get() == hw.Live {
		if r.Firmware.ModeState == hw.Denied {
			return "以管理员身份运行可读取性能模式和充电上限"
		}
		return fmt.Sprintf("%s  ·  %s  ·  只读检测", r.Board, r.Battery())
	}
	return "模拟设备  ·  " + r.Board + "  ·  所有操作仅在内存中生效"
}
