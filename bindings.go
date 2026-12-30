package main

import (
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const (
	miTap = iota
	miDouble
	miHold
	settingsKey
	assistantKey
	projectionKey
	keyCount
)

var keyNames = [keyCount]string{"Mi 单击", "Mi 双击", "Mi 长按", "设置键", "AI 键", "投影键"}
var actions = []string{"无动作", "循环性能", "切换限充", "快捷面板", "保持唤醒", "监视器", "出行充电", "触控板", "触摸屏", "自动亮度", "循环刷新率", "关闭屏幕", "投影", "截图", "Windows 设置", "Copilot", "计算器", "播放或暂停", "下一首", "上一首", "停止"}

func defaultBindings() [keyCount]string {
	return [keyCount]string{"循环性能", "切换限充", "快捷面板", "切换限充", "Copilot", "投影"}
}
func validBindings(bindings [keyCount]string) bool {
	for _, v := range bindings {
		if !slices.Contains(actions, v) {
			return false
		}
	}
	return true
}

func choose(label, current string, options []string, change func(string)) {
	sel := ui.NewSignal(current)
	ui.Select(sel, options).Label("选择"+label).Style(s.Width(206), s.Height(32))
	ui.Watch(sel.Get, func(v, prev string) {
		if prev != "" && v != prev {
			change(v)
		}
	})
}

func (a *panel) trigger(index int) {
	cfg := a.cfg.Peek()
	if index < 0 || index >= len(cfg.Bindings) || index <= miHold && cfg.MiDisabled {
		return
	}
	action := cfg.Bindings[index]
	if index == settingsKey && a.panelVisible != nil && a.panelVisible() {
		action = "切换限充"
	}
	switch action {
	case "无动作":
		return
	case "循环性能":
		if r := a.report.Peek(); r != nil {
			modes := cfg.visible(r, supply(r))
			if len(modes) > 0 {
				a.dispatch(modes[(slices.Index(modes, r.Firmware.Mode)+1)%len(modes)])
			}
		}
	case "切换限充":
		if r := a.report.Peek(); r != nil {
			if r.Firmware.Limit == 100 {
				a.dispatch("保护")
			} else {
				a.dispatch("充满")
			}
		}
	case "快捷面板":
		if a.showPanel != nil {
			a.showPanel()
		}
	case "监视器":
		a.monitor.open()
	case "保持唤醒":
		a.dispatch("唤醒")
	case "出行充电":
		a.dispatch("出行")
	case "触控板":
		a.dispatch("touchpad")
	case "触摸屏":
		a.dispatch("touchscreen")
	case "循环刷新率":
		if !cfg.HideRate {
			a.dispatch("轮换")
		}
	case "关闭屏幕":
		a.dispatch("熄屏")
	case "自动亮度":
		if r := a.report.Peek(); r == nil || r.Light != hw.OK {
			a.feedback("环境光传感器不可用")
			return
		}
		a.policy(func(v *settings) {
			v.AutoLight = !v.AutoLight
			if v.AutoLight {
				v.Remember = false
			}
		})
	default:
		if a.source.Peek() != hw.Live {
			a.feedback("模拟 · " + action)
			return
		}
		if !a.writable() {
			return
		}
		var err error
		switch action {
		case "Windows 设置":
			err = mygo.Shell.OpenExternal("ms-settings:")
		case "Copilot":
			err = mygo.Shell.OpenExternal("ms-copilot:")
		case "计算器":
			err = mygo.Shell.OpenExternal("calculator:")
		case "截图":
			err = mygo.Shell.OpenExternal("ms-screenclip:")
		default:
			err = hw.Shortcut(action)
		}
		if err != nil {
			a.feedback("无法执行 · " + action)
		}
	}
}
