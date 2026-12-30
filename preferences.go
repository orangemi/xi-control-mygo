package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func (a *panel) tabs(p palette) {
	row().Children(func() {
		for _, tab := range []string{"常规", "电源", "电池", "屏幕", "曲线", "监控", "按键"} {
			bg, fg := p.cell, p.dim
			if a.page.Get() == tab {
				bg, fg = p.card.Mix(blue, .23), p.text
			}
			p.button(tab, func() { a.page.Set(tab) }).Style(s.Height(34), s.Grow(1), s.Width(0), s.Background(bg), s.Radius(9)).Children(func() { ui.Text(tab).Style(s.TextColor(fg)) })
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
	note := func(msg string) { ui.Text(msg).Style(s.TextColor(p.dim), s.FontSize(12), s.NoWrap(true)).Tooltip(msg) }
	toggle := func(label string, on bool, field func(*settings) *bool) {
		option(label, label, on, func() { a.policy(func(v *settings) { *field(v) = !on }) })
	}
	step := func(name string, value, lo, hi, delta int, unit string, apply func(int)) {
		option(name+"减少", "−", false, func() { apply(max(lo, value-delta)) })
		ui.Text(fmt.Sprint(value) + unit).Style(s.Width(60))
		option(name+"增加", "＋", false, func() { apply(min(hi, value+delta)) })
	}
	sim := a.source.Get() != hw.Live
	switch page {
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
			choose("温度来源", labelOr(c.Meters.Sensor, "热点"), append([]string{"热点"}, names...), func(name string) {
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
	case "按键":
		note("使用下拉菜单分配动作。Mi 键的双击与长按时间可以在常规页调整。")
		for i, title := range keyNames {
			if i == 3 {
				rule()
			}
			line(title, func() {
				choose(title, c.Bindings[i], actions, func(action string) { a.configure(func(v *settings) { v.Bindings[i] = action }) })
				if sim {
					option("模拟"+title, "试用", false, func() { a.trigger(i) })
				}
			})
		}
		line("恢复默认", func() {
			option("重置按键", "重置按键", false, func() { a.configure(func(v *settings) { v.Bindings = defaultBindings() }) })
		})
		note("快捷面板打开时，设置键固定切换限充。模拟试用不会调用 Windows 系统快捷键。")
	case "电源":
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
			ui.Text(labelOr(r.Policy.Overlay, "无法读取"))
		})
		note(labelOr(conflict(r.Policy), "节能与静音对应最佳能效，智能与均衡对应平衡，高性能与全速对应最佳性能。"))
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
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择 PCM WAV 提示音", Filters: []mygo.FileFilter{{Name: "PCM WAV", Extensions: []string{"wav"}}}})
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
					note(filepath.Base(c.SoundFile))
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
				ui.Text(name)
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
		if len(r.Display.Rates) > 1 {
			line("刷新率", func() {
				if !c.HideRate {
					option("自动刷新率", "自动", c.AutoRate, func() { a.dispatch("自动刷新率") })
					toggle("保持", c.HoldRate, func(v *settings) *bool { return &v.HoldRate })
					option("轮换", "轮换", false, func() { a.dispatch("轮换") })
				}
				option("隐藏刷新率", "隐藏入口", c.HideRate, func() {
					a.configure(func(v *settings) {
						v.HideRate = !v.HideRate
						if v.HideRate {
							v.HoldRate = false
							v.AutoRate = false
						}
					})
				})
				ui.Text(fmt.Sprintf("%d Hz", r.Display.Hz))
			})
			if !c.HideRate {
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
			}
		} else {
			note("未找到支持多档刷新率的独立内屏")
		}
	}
	if sim && page != "按键" && page != "监控" {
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
	note(labelOr(a.message.Get(), "高亮表示已选中，修改后自动保存。模拟设置仅本次有效。"))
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
