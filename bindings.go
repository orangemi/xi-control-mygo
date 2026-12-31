package main

import (
	"context"
	"slices"
	"strings"
	"time"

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
	copilotKey
	keyCount
)

var keyNames = [keyCount]string{"Mi 单击", "Mi 双击", "Mi 长按", "设置键", "AI 键", "投影键", "Copilot 键"}
var actions = []string{"无动作", "循环性能", "切换限充", "快捷面板", "保持唤醒", "监视器", "出行充电", "触控板", "触摸屏", "自动亮度", "循环刷新率", "关闭屏幕", "自定义启动", "投影", "截图", "Windows 设置", "Copilot", "计算器", "播放或暂停", "下一首", "上一首", "停止"}

func defaultBindings() [keyCount]string {
	return [keyCount]string{"循环性能", "切换限充", "快捷面板", "切换限充", "Copilot", "投影", "无动作"}
}
func validBindings(bindings [keyCount]string) bool {
	for _, v := range bindings {
		if !slices.Contains(actions, v) {
			return false
		}
	}
	return true
}

func choose(p palette, label, current string, options []string, change func(string)) {
	sel := ui.NewSignal(current)
	ui.SelectNamed(sel, options, func(value string) string {
		if label == "温度来源" && value != "热点" {
			return value
		}
		return p.tr(value)
	}).Label(p.tr("选择"+label)).Style(s.Width(206), s.Height(32), s.Background(p.cell), s.TextColor(p.text), s.BorderColor(p.border))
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
	a.runAction(action, cfg.Launch[index])
}
func (a *panel) runAction(action string, launch hw.LaunchTarget) {
	cfg := a.cfg.Peek()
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
		if cfg.HideAwake {
			return
		}
		a.dispatch("唤醒")
	case "出行充电":
		a.dispatch("出行")
	case "触控板":
		if cfg.Pad.Hidden {
			return
		}
		a.dispatch("touchpad")
	case "触摸屏":
		if cfg.Screen.Hidden {
			return
		}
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
		case "自定义启动":
			if launch.Path == "" {
				a.feedback("请先编辑自定义启动目标")
				return
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				if hw.Launch(ctx, launch) != nil {
					a.post(func() {
						if a.running && a.source.Peek() == hw.Live {
							a.feedback("启动失败 · 请检查路径和桌面用户")
						}
					})
				}
			}()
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

func (a *panel) launchEditor(p palette, i int, initial hw.LaunchTarget, note func(string), line func(string, func()), option func(string, string, bool, func())) {
	path, args := ui.NewSignal(initial.Path), ui.NewSignal(initial.Arguments)
	errorText := ui.NewSignal("")
	name := "触控板重按"
	if i < keyCount {
		name = keyNames[i]
	}
	note(name + " · 自定义启动")
	line("程序或文档", func() {
		ui.TextInput(path).Placeholder(p.tr("文件完整路径或 https:// 地址")).Label(p.tr("启动目标")).Style(s.Width(452), s.Height(36))
	})
	note("可使用 %USERPROFILE% 等环境变量。含空格的路径不需要引号。")
	line("启动参数", func() {
		ui.TextInput(args).Placeholder(p.tr("可选，仅用于程序")).Label(p.tr("启动参数输入")).Style(s.Width(452), s.Height(36))
	})
	note("程序以当前桌面用户的普通权限运行。模拟模式不会打开目标。")
	p.dynamic(errorText.Get)
	line("操作", func() {
		option("保存启动目标", "保存", true, func() {
			t := hw.LaunchTarget{Path: strings.Trim(strings.TrimSpace(path.Peek()), `"`), Arguments: strings.TrimSpace(args.Peek())}
			if t.Path == "" || strings.ContainsAny(t.Path+t.Arguments, "\x00\r\n") {
				errorText.Set("请填写有效的启动目标")
				return
			}
			a.configure(func(c *settings) {
				if i == keyCount {
					c.Gestures.Launch = t
				} else {
					c.Launch[i] = t
				}
			})
			if i == keyCount && a.cfg.Peek().Gestures.Launch == t || i < keyCount && a.cfg.Peek().Launch[i] == t {
				a.editingKey.Set(-1)
			}
		})
		option("取消编辑", "取消", false, func() { a.editingKey.Set(-1) })
	})
}

func (c settings) allowsAction(action string) bool {
	switch action {
	case "触控板":
		return !c.Pad.Hidden
	case "触摸屏":
		return !c.Screen.Hidden
	case "保持唤醒":
		return !c.HideAwake
	case "循环刷新率":
		return !c.HideRate
	}
	return true
}
func (c settings) availableActions() []string {
	return slices.DeleteFunc(slices.Clone(actions), func(action string) bool { return !c.allowsAction(action) })
}
func (c settings) activeAction(action string) string {
	if !c.allowsAction(action) {
		return "无动作"
	}
	return action
}
