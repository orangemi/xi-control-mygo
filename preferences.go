package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func (a *panel) tabs(p palette) {
	ui.Column().Style(s.Width(120), s.Gap(4)).Children(func() {
		for _, tab := range []string{"常规", "功能", "电池", "屏幕", "曲线", "触控板", "性能", "按键", "提示", "监控", "关于"} {
			if tab == "触控板" && a.cfg.Get().Pad.Hidden {
				continue
			}
			bg, fg := p.cell, p.dim
			if a.page.Get() == tab {
				bg, fg = p.card.Mix(blue, .23), p.text
			}
			p.button(tab, func() { a.editingKey.Set(-1); a.page.Set(tab) }).Style(s.Height(39), s.PaddingX(12), s.Justify(s.Start), s.Width(s.Fill), s.Background(bg), s.Radius(9)).Children(func() { ui.Text(p.tr(tab)).Style(s.TextColor(fg)) })
		}
	})
}

func batteryInfo(r *hw.Report) string {
	number := func(n *int, unit string) string {
		if n == nil {
			return "—"
		}
		if unit == "次" {
			return fmt.Sprintf("%d 次", *n)
		}
		return fmt.Sprintf("%.1f %s", float64(*n)/1000, unit)
	}
	health := "—"
	if r.Firmware.Health > 0 {
		health = fmt.Sprintf("%d%%", r.Firmware.Health)
	} else if r.DesignMWh != nil && *r.DesignMWh > 0 && r.FullMWh != nil {
		health = fmt.Sprintf("%.0f%%", float64(*r.FullMWh)*100/float64(*r.DesignMWh))
	}
	return fmt.Sprintf("健康 %s    循环 %s    满充 %s    设计 %s    电池 %s", health, number(r.Cycles, "次"), number(r.FullMWh, "Wh"), number(r.DesignMWh, "Wh"), number(r.BatteryMW, "W"))
}

func (a *panel) more(p palette, page string, r *hw.Report, c settings, line func(string, func()), option func(string, string, bool, func()), rule func()) {
	note := func(msg string) {
		ui.Text(p.tr(msg)).Style(s.TextColor(p.dim), s.FontSize(12), s.NoWrap(true)).Tooltip(p.tr(msg))
	}
	toggle := func(label string, on bool, field func(*settings) *bool) {
		option(label, label, on, func() { a.policy(func(v *settings) { *field(v) = !on }) })
	}
	step := func(name string, value, lo, hi, delta int, unit string, apply func(int)) {
		option(name+"减少", "−", false, func() { apply(max(lo, value-delta)) })
		ui.Text(p.tr(fmt.Sprint(value) + unit)).Style(s.Width(60))
		option(name+"增加", "＋", false, func() { apply(min(hi, value+delta)) })
	}
	sim := a.source.Get() != hw.Live
	switch page {
	case "关于":
		a.about(p, r, line, option, note, rule)
	case "监控":
		line("监视器", func() {
			option("打开监视器", "打开监视器", false, a.monitor.open)
			option("第二托盘图标", "第二托盘图标", c.Meters.Tray, func() { a.configure(func(v *settings) { v.Meters.Tray = !v.Meters.Tray }) })
		})
		note("点击指标图标打开监视器，右键选择指标。关闭窗口和图标后自动停止采样。")
		rule()
		line("默认视图", func() {
			for i, label := range layoutNames {
				option("视图"+label, label, c.Meters.Layout == i, func() { a.configure(func(v *settings) { v.Meters.Layout = i }) })
			}
		})
		line("大字与托盘", func() {
			for _, name := range meterNames {
				option("指标"+name, name, c.Meters.Metric == name, func() { a.configure(func(v *settings) { v.Meters.Metric = name }) })
			}
		})
		line("温度来源", func() {
			names := slices.Clone(a.monitor.sensors.Get())
			if c.Meters.Sensor != "" && !slices.Contains(names, c.Meters.Sensor) {
				names = append(names, c.Meters.Sensor)
			}
			choose(p, "温度来源", labelOr(c.Meters.Sensor, "热点"), append([]string{"热点"}, names...), func(name string) {
				if name == "热点" {
					name = ""
				}
				a.configure(func(v *settings) { v.Meters.Sensor = name })
			})
		})
		note("热点取可用传感器中的最高温度。打开监视器采样后可选单个传感器。")
		rule()
		line("刷新间隔", func() {
			for _, sec := range []int{1, 2, 5, 10} {
				label := fmt.Sprintf("%d 秒", sec)
				option("间隔"+label, label, c.Meters.Seconds == sec, func() { a.configure(func(v *settings) { v.Meters.Seconds = sec }) })
			}
		})
		note("最多保留最近 60 个采样点。缺失的指标显示为短横线，温度达到 85 °C 时标红。")
	case "触控板":
		info := r.Touchpad
		if _, ok := padDevice(r); !ok || c.Pad.Hidden {
			note("请先显示并启用唯一的物理触控板 · " + r.DeviceStatus("touchpad"))
			break
		}
		tab := a.pad.tab.Get()
		if tab == "滑动" && !info.Raw || tab == "按压" && !info.Haptic {
			tab = "防误触"
		}
		row().Children(func() {
			for _, item := range []string{"防误触", "滑动", "按压"} {
				if item == "滑动" && !info.Raw || item == "按压" && !info.Haptic {
					continue
				}
				option("触控板"+item, item, tab == item, func() { a.pad.tab.Set(item) })
			}
			ui.Spacer()
			p.dynamic(a.pad.status.Get).Style(s.FontSize(11), s.TextColor(p.dim), s.Shrink(1))
		})
		if tab != "防误触" {
			a.gesturePage(p, r, c, tab, line, option, note, rule)
			break
		}
		if info.State != hw.OK {
			note("底部区域 · " + info.State.String())
			break
		}
		guard := c.Curtain
		line("底部防误触", func() {
			option("底部防误触", "启用", guard.Active, func() { a.curtain(!guard.Active, guard.MM) })
			ui.Text(p.tr("  " + fmt.Sprintf("%d mm", guard.MM))).Style(s.TextColor(p.dim))
		})
		note("屏蔽从底部区域开始的触摸。保留从上方移入的拖动和触控板实体按压。")
		rule()
		line("区域高度", func() {
			for _, mm := range curtainSizes {
				label := fmt.Sprintf("%d mm", mm)
				option("区域"+label, label, guard.MM == mm, func() {
					if guard.Active {
						a.curtain(true, mm)
					} else {
						a.configure(func(v *settings) { v.Curtain.MM = mm })
					}
				})
			}
		})
		row().Style(s.Justify(s.Center)).Children(func() {
			ui.Column().Style(s.Width(300), s.Height(163), s.Background(p.cell), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(14), s.Padding(6)).Children(func() {
				ui.Spacer()
				label := "预览 · 未启用"
				bg := p.cell.Mix(p.text, .09)
				if guard.Active {
					label = "防误触区域"
					bg = p.cell.Mix(blue, .38)
				}
				row().Style(s.Height(float32(guard.MM)*3), s.Radius(8), s.Background(bg), s.Justify(s.Center)).Children(func() {
					ui.Text(p.tr(fmt.Sprintf("%s  ·  %d mm", label, guard.MM))).Style(s.FontSize(12))
				})
			})
		})
		rule()
		current := "系统默认"
		if info.Bottom.Exists {
			current = fmt.Sprintf("%.2f mm", float64(info.Bottom.Value)/100)
		}
		note("当前底部区域 · " + current + "    关闭防误触时恢复原值，保留其他工具的修改。")
		if info.HighestSensitivity {
			note("触控板处于最高灵敏度，防误触可能无效。可在 Windows 设置中调低灵敏度。")
		}
		if guard.Active && info.Bottom != guard.Last {
			note("检测到外部修改。关闭防误触后可重新启用。")
		}
		note("本机启用或调整会改变全机设置，并短暂重启触控板。退出应用后仍生效。")
	case "提示":
		line("显示位置", func() {
			ui.Column().Style(s.Gap(5)).Children(func() {
				for j := 0; j < 3; j++ {
					row().Children(func() {
						for i := j * 3; i < j*3+3; i++ {
							label := []string{"左上", "上方", "右上", "左侧", "居中", "右侧", "左下", "下方", "右下"}[i]
							option("位置"+label, label, c.OSD.Position == i, func() { a.configure(func(v *settings) { v.OSD.Position = i }) })
						}
					})
				}
			})
			ui.Spacer()
			option("示例浮层", "预览提示", false, func() { a.feedback("性能模式 · 智能") })
		})
		note("提示显示在鼠标所在屏幕，不抢焦点。位置和透明度在下次提示时生效。")
		rule()
		line("显示时长", func() {
			for _, ms := range []int{1000, 1500, 2000, 2800, 4000, 6000} {
				label := fmt.Sprintf("%g 秒", float64(ms)/1000)
				option("时长"+label, label, c.OSDMS == ms, func() { a.configure(func(v *settings) { v.OSDMS = ms }) })
			}
		})
		line("不透明度", func() {
			for _, v := range []int{50, 65, 80, 95, 100} {
				label := fmt.Sprintf("%d%%", v)
				option("不透明度"+label, label, c.OSD.Opacity == v, func() { a.configure(func(c *settings) { c.OSD.Opacity = v }) })
			}
			option("淡出", "淡出", c.OSD.Fade, func() { a.configure(func(v *settings) { v.OSD.Fade = !v.OSD.Fade }) })
		})
		rule()
		line("锁定键提示", func() {
			for i, name := range lockNames {
				option("提示"+name, name, !c.OSD.Hidden[i], func() { a.configure(func(v *settings) { v.OSD.Hidden[i] = !v.OSD.Hidden[i] }) })
			}
		})
		if sim {
			line("模拟事件", func() {
				for _, event := range []struct {
					name        string
					code, value byte
				}{{"背光", 5, 5}, {"麦克风", 0x21, 0}, {"Caps Lock", 9, 1}, {"弱供电", 12, 1}} {
					option("模拟"+event.name, event.name, false, func() { a.hardwareKey(hw.KeyEvent{Code: event.code, Value: event.value}) })
				}
			})
		}
		note("锁定键和背光提示需要厂商提供相应的硬件事件。")
	case "按键":

		note("使用下拉菜单分配动作。Mi 键的双击与长按时间可以在常规页调整。")
		for i, title := range keyNames {
			if i == settingsKey {
				rule()
			}
			line(title, func() {
				choose(p, title, c.activeAction(c.Bindings[i]), c.availableActions(), func(action string) { a.configure(func(v *settings) { v.Bindings[i] = action }) })
				if c.Bindings[i] == "自定义启动" {
					option("编辑"+title, "编辑目标", false, func() { a.editingKey.Set(i) })
				}
				if sim {
					option("模拟"+title, "试用", false, func() { a.trigger(i) })
				}
			})
		}
		line("恢复默认", func() {
			option("重置按键", "重置按键", false, func() {
				a.configure(func(v *settings) { v.Bindings = defaultBindings(); v.Launch = [keyCount]hw.LaunchTarget{} })
			})
		})
		note("面板打开时设置键切换限充。Copilot 选无动作时交给系统。模拟试用不会启动程序。")
		if a.lastKey.Get() != "" {
			row().Children(func() {
				note(a.lastKey.Get())
				option("复制事件", "复制事件", false, func() {
					if a.copyText != nil {
						a.copyText(strings.Join(a.keyLog, "\r\n"))
					}
				})
			})
		}
	case "功能":
		for _, kind := range []string{"touchscreen", "touchpad"} {
			name := deviceName(kind)
			line(name, func() {
				pref := c.touch(kind)
				option(name+"显示", "显示开关", !pref.Hidden, func() {
					a.configure(func(c *settings) { v := c.touch(kind); v.Hidden = !v.Hidden })
				})
				option(name+"保持关闭", "重启后保持关闭", pref.KeepOff, func() {
					a.configure(func(c *settings) { v := c.touch(kind); v.KeepOff = !v.KeepOff })
				})
				if r != nil {
					ui.Text(p.tr(r.DeviceStatus(kind))).Style(s.TextColor(p.dim))
				}
			})
		}
		rule()

		line("保持唤醒", func() {
			if !c.HideAwake {
				option("保持唤醒", "保持唤醒", a.state.Awake, func() { a.dispatch("唤醒") })
			}
			toggle("允许定时熄屏", c.AllowDark, func(v *settings) *bool { return &v.AllowDark })
			option("隐藏唤醒", "隐藏入口", c.HideAwake, func() {
				if a.state.Awake {
					a.feedback("请先关闭保持唤醒")
					return
				}
				a.configure(func(v *settings) { v.HideAwake = !v.HideAwake })
			})
		})
		note("保持唤醒期间仅接电合盖时阻止睡眠。使用电池时沿用系统合盖策略。")
		line("单次操作", func() { option("关闭屏幕", "关闭屏幕", false, func() { a.dispatch("熄屏") }) })

		line("刷新率", func() {
			option("隐藏刷新率", "隐藏入口", c.HideRate, func() {
				a.configure(func(v *settings) {
					v.HideRate = !v.HideRate
					if v.HideRate {
						v.HoldRate = false
						v.AutoRate = false
					}
				})
			})
		})
		note("关闭时保留原有按键映射，重新显示后恢复。")
	case "性能":
		if r != nil {
			all := defaults()
			for src, name := range []string{"电池模式", "接电模式"} {
				line(name, func() {
					visible := c.visible(r, src)
					for _, mode := range all.visible(r, src) {
						if c.Rejected[0]&c.Rejected[1]&bit(mode) != 0 {
							continue
						}
						option(name+mode, mode, slices.Contains(visible, mode), func() {
							a.configure(func(v *settings) {
								if !v.toggleMode(r, mode, src) {
									a.feedback("每种供电至少保留两个模式")
								}
							})
						})
					}
				})
			}
		}
		ui.Text(p.tr("高亮的模式会出现在面板和 Mi 键循环中，每组至少保留两个。")).Style(s.FontSize(12), s.TextColor(p.dim))
		rule()

		line("启动与插拔", func() {
			for _, mode := range []string{"不更改", "恢复上次", "固定当前", "按供电"} {
				option(mode, mode, c.Startup == mode, func() {
					if mode == "固定当前" && r.Firmware.ModeState != hw.OK {
						a.feedback("当前模式未知")
						return
					}
					a.policy(func(v *settings) {
						v.Startup = mode
						if mode == "固定当前" {
							v.FixedMode = r.Firmware.Mode
						}
						if mode == "恢复上次" && v.LastMode == "" {
							v.LastMode = r.Firmware.Mode
						}
					})
				})
			}
		})
		note("启动、唤醒及供电变化后生效。固定档 · " + labelOr(c.FixedMode, "未设置") + "     上次选择 · " + labelOr(c.LastMode, "未记录"))
		for src, name := range []string{"电池供电", "接通电源"} {
			line(name, func() {
				choices := append([]string{""}, c.visible(r, src)...)
				for _, mode := range choices {
					label := labelOr(mode, "不变")
					option(name+label, label, c.Profiles[src] == mode, func() { a.policy(func(v *settings) { v.Profiles[src] = mode; v.Startup = "按供电" }) })
				}
			})
		}
		rule()
		line("系统模式", func() {
			toggle("联动 Windows", c.SyncPower, func(v *settings) *bool { return &v.SyncPower })
			ui.Text(p.tr(labelOr(r.Policy.Overlay, "无法读取")))
		})
		note(labelOr(conflict(r.Policy), "节能与静音对应最佳能效，智能与均衡对应平衡，高性能与全速对应最佳性能。"))
		rule()
	case "电池":
		note(batteryInfo(r))
		adapter := charger(r.Firmware, c.WeakWatts)
		if r.Online != nil && !*r.Online {
			adapter = "未接入充电器"
		}
		note(r.Battery() + "    " + adapter + "    上限 " + r.Firmware.LimitLabel())
		line("充电器", func() {
			toggle("功率提示", c.ShowWatts, func(v *settings) *bool { return &v.ShowWatts })
			for _, n := range []int{0, 30, 45, 60, 90} {
				label := fmt.Sprintf("%d W", n)
				if n == 0 {
					label = "不判弱充"
				}
				option("弱充"+label, label, c.WeakWatts == n, func() { a.configure(func(v *settings) { v.WeakWatts = n }) })
			}
		})
		rule()
		if c.ChargeRejected || r.Firmware.LimitState == hw.Rejected {
			note("固件拒绝了限充。软件提醒不会停止充电，请手动拔电。")
			line("软件提醒", func() {
				toggle("启用提醒", c.SoftAlert, func(v *settings) *bool { return &v.SoftAlert })
				toggle("提醒声音", c.SoftSound, func(v *settings) *bool { return &v.SoftSound })
				step("提醒阈值", c.SoftLimit, 50, 95, 5, "%", func(n int) { a.policy(func(v *settings) { v.SoftLimit = n }) })
			})
			line("重复提醒", func() {
				step("提醒间隔", c.RepeatMin, 5, 60, 5, " 分钟", func(n int) { a.policy(func(v *settings) { v.RepeatMin = n }) })
				step("重复次数", c.RepeatMax, 0, 10, 1, " 次", func(n int) { a.policy(func(v *settings) { v.RepeatMax = n }) })
			})
		} else {
			line("基础保护", func() {
				for _, n := range hw.Thresholds {
					label := fmt.Sprint(n) + "%"
					option("保护"+label, label, c.Threshold == n, func() { a.threshold(n) })
				}
				option("启用基础档", "应用", false, func() { a.dispatch("保护") })
			})
			line("出行上限", func() {
				for _, n := range []int{50, 60, 70, 80, 100} {
					if n <= c.Threshold {
						continue
					}
					label := fmt.Sprint(n) + "%"
					option("出行"+label, label, c.TravelGoal == n, func() {
						if c.Traveling {
							a.feedback("请先取消出行充电")
							return
						}
						a.configure(func(v *settings) { v.TravelGoal = n })
					})
				}
				label := "开始出行"
				if c.Traveling {
					label = "取消出行"
				}
				option(label, label, c.Traveling, func() { a.dispatch("出行") })
			})
			note("先应用基础档，再临时提高充电上限。拔电或选择基础档会恢复保护。")
			line("到达提醒", func() {
				toggle("提示音", c.TravelSound, func(v *settings) *bool { return &v.TravelSound })
				toggle("锁屏声音", c.LockSound, func(v *settings) *bool { return &v.LockSound })
				toggle("锁屏通知", c.LockToast, func(v *settings) *bool { return &v.LockToast })
			})
			line("提示音文件", func() {
				option("选择 WAV", "选择 WAV", false, func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: p.tr("选择 PCM WAV 提示音"), Filters: []mygo.FileFilter{{Name: "PCM WAV", Extensions: []string{"wav"}}}})
					if err != nil {
						a.feedback(err.Error())
						return
					}
					if len(paths) > 0 {
						a.configure(func(v *settings) { v.SoundFile = paths[0] })
					}
				})
				option("默认提示音", "恢复默认", false, func() { a.configure(func(v *settings) { v.SoundFile = "" }) })
				if c.SoundFile != "" {
					ui.Text(filepath.Base(c.SoundFile)).Style(s.Shrink(1), s.NoWrap(true), s.FontSize(12), s.TextColor(p.dim))
				}
			})
		}
	case "屏幕":
		info := "内屏亮度未知"
		if r.Bright != nil {
			info = fmt.Sprintf("内屏亮度 %d%%", *r.Bright)
		}
		if r.Lux != nil {
			info += fmt.Sprintf("    环境光 %.1f lux", *r.Lux)
		}
		if r.Policy.Adaptive != nil && *r.Policy.Adaptive {
			info += "    Windows 自适应亮度已开启，暂停自动调光与限亮"
		}
		note(info)
		line("亮度", func() {
			option("分开记忆", "分开记忆", c.Remember, func() {
				a.policy(func(v *settings) {
					v.Remember = !v.Remember
					if v.Remember {
						v.AutoLight = false
					}
				})
			})
			toggle("启用上限", c.Cap, func(v *settings) *bool { return &v.Cap })
			if r.Light == hw.OK {
				option("感光调节", "感光调节", c.AutoLight, func() {
					a.policy(func(v *settings) {
						v.AutoLight = !v.AutoLight
						if v.AutoLight {
							v.Remember = false
						}
					})
				})
			}
		})
		line("上限", func() {
			for src, name := range []string{"电池", "接电"} {
				ui.Text(p.tr(name))
				step(name+"上限", c.Caps[src], 5, 100, 5, "%", func(n int) { a.policy(func(v *settings) { v.Caps[src] = n }) })
			}
		})
		line("感光惯性", func() {
			step("中位数", c.MedianSec, 0, 60, 1, " 秒", func(n int) { a.policy(func(v *settings) { v.MedianSec = n }) })
			toggle("学习调节", c.Learn, func(v *settings) *bool { return &v.Learn })
		})
		line("关闭学习后", func() {
			for _, mode := range []string{"始终", "仅电池", "关闭"} {
				option("自动回归"+mode, mode, c.Return == mode, func() { a.policy(func(v *settings) { v.Return = mode }) })
			}
			note("自动回归感光曲线")
		})
		rule()
		if c.HideRate {
			break
		}
		if len(r.Display.Rates) > 1 {
			line("刷新率", func() {
				option("自动刷新率", "自动", c.AutoRate, func() { a.dispatch("自动刷新率") })
				toggle("保持", c.HoldRate, func(v *settings) *bool { return &v.HoldRate })
				option("轮换", "轮换", false, func() { a.dispatch("轮换") })
				ui.Text(p.tr(fmt.Sprintf("%d Hz", r.Display.Hz)))
			})
			for src, name := range []string{"电池档", "接电档", "按键轮换"} {
				line(name, func() {
					for _, hz := range r.Display.Rates {
						on := slices.Contains(c.cycleRates(r.Display.Rates), hz)
						if src < 2 {
							on = closest(r.Display.Rates, c.Rates[src]) == hz
						}
						label := fmt.Sprintf("%d Hz", hz)
						option(name+label, label, on, func() {
							a.policy(func(v *settings) {
								if src < 2 {
									v.Rates[src] = hz
									return
								}
								set := slices.Clone(v.cycleRates(r.Display.Rates))
								if on {
									set = slices.DeleteFunc(set, func(n int) bool { return n == hz })
								} else {
									set = append(set, hz)
								}
								v.Cycle = [16]int{}
								if len(set) >= 2 {
									copy(v.Cycle[:], set)
								}
							})
						})
					}
				})
			}
		} else {
			note("未找到支持多档刷新率的独立内屏")
		}
	}
	if sim && slices.Contains([]string{"性能", "电池", "屏幕"}, page) {
		line("模拟操作", func() {
			option("插拔电源", "插拔电源", false, func() { a.demoEvent("power") })
			if page == "电池" {
				option("增加电量", "电量 +5%", false, func() { a.demoEvent("battery") })
			}
			if page == "屏幕" {
				option("模拟亮度", "亮度 +5%", false, func() { a.demoEvent("bright") })
				option("改变光照", "改变光照", false, func() { a.demoEvent("lux") })
			}
		})
	}
	ui.Dynamic(func() {
		note(labelOr(a.message.Get(), "高亮表示已选中，修改后自动保存。模拟设置仅本次有效。"))
	})
}

func labelOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func (a *panel) demoEvent(kind string) {
	if a.source.Peek() == hw.Live {
		return
	}
	a.simulate(func(ctx context.Context, c *control) (string, error) {
		r := &c.r
		switch kind {
		case "power":
			ac := !*r.Online
			r.Online = &ac
			mw := -9100
			if ac {
				mw = 18400
			}
			r.BatteryMW = &mw
			charging := ac && *r.Percent < 100
			r.Charging = &charging
			if err := errors.Join(c.restoreLimit(ctx), c.performance(ctx), c.syncOverlay()); err != nil {
				return "", err
			}
		case "battery":
			n := min(100, *r.Percent+5)
			r.Percent = &n
		case "bright":
			n := min(100, *r.Bright+5)
			r.Bright = &n
		case "lux":
			if r.Lux != nil {
				lux := math.Mod(*r.Lux+300, 1800)
				r.Lux = &lux
			}
		}
		return r.Battery(), c.update(ctx, time.Now(), kind == "power")
	})
}
