package main

import (
	"context"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const settingsWidth, settingsHeight = 818, 608

func (a *panel) threshold(n int) {
	r := a.report.Peek()
	c := a.cfg.Peek()
	if c.Traveling {
		a.feedback("请先取消出行充电")
		return
	}
	if c.Threshold == n {
		return
	}
	if a.source.Peek() == hw.Live && c.Target > 0 && c.Target < 100 {
		if !a.writable() || r == nil {
			a.feedback("请以管理员身份运行后调整保护上限")
			return
		}
		a.worker(func(ctx context.Context, c *control) (string, error) {
			err := c.firmware(ctx, "", n, true)
			return "充电上限 · " + c.r.Firmware.LimitLabel(), err
		})
		return
	}
	a.configure(func(c *settings) {
		c.Threshold = n
		if c.TravelGoal <= n {
			c.TravelGoal = 100
		}
	})
	if a.source.Peek() != hw.Live && r != nil && r.Firmware.Limit == c.Threshold {
		a.dispatch("保护")
	}
}

func (a *panel) settingsView() {
	ui.Dynamic(func() {
		p := a.palette()

		ui.Column().FocusGroup(ui.Horizontal|ui.Vertical).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.card), s.TextColor(p.text), s.Padding(18, 22), s.Justify(s.SpaceBetween), s.FontSize(13)).Children(func() {
			row().Children(func() {
				ui.Text(p.tr("设置")).Style(s.FontSize(19), s.FontWeight(s.Bold))
				ui.Spacer()
				p.dynamic(func() string {
					source := a.source.Get()
					status := "模拟 · " + source.Label() + " · 仅本次有效"
					if source == hw.Live {
						status = "本机只读 · 控制硬件需以管理员身份运行"
						if a.writable() {
							status = "本机控制 · Mi 键" + a.watcher.Get()
						}
					}
					return status
				}).Style(s.TextColor(p.dim))
			})
			row().Style(s.Height(0), s.Grow(1), s.Align(s.Stretch), s.Gap(18), s.PaddingTop(16)).Children(func() {
				ui.Dynamic(func() { a.tabs(p) })
				ui.Box().Style(s.Width(1), s.Background(p.border))
				ui.Column().Style(s.Width(0), s.Grow(1), s.Justify(s.SpaceBetween)).Children(func() {
					ui.DynamicOn(a.page.Get, func(page string) {
						if page == "曲线" {
							a.curveView(p)
							return
						}
						a.settingsPage(p, page)
					})
				})
			})
		})
	})
}

func (a *panel) settingsPage(p palette, page string) {
	option := func(label, text string, on bool, run func()) {
		bg, fg := p.cell, p.dim
		if on {
			bg, fg = p.card.Mix(blue, 0.26), p.text
		}
		p.button(label, func() {
			if !a.busy.Peek() {
				run()
			}
		}).Style(s.Height(31), s.Radius(8), s.PaddingX(9), s.Background(bg)).Children(func() {
			ui.Text(p.tr(text)).Style(s.TextColor(fg))
		})
	}
	line := func(name string, content func()) {
		row().Children(func() {
			ui.Text(p.tr(name)).Style(s.Width(108), s.TextColor(p.dim), s.FontSize(12))
			content()
		})
	}
	choices := func(label string, current int, values []int, apply func(*settings, int)) {
		for _, v := range values {
			name := strconv.Itoa(v) + " ms"
			if v == 0 {
				name = "关闭"
			}
			option(label+name, name, current == v, func() { a.configure(func(c *settings) { apply(c, v) }) })
		}
	}
	rule := func() { ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(p.border)) }

	ui.Dynamic(func() {
		if page == "按键" || page == "触控板" {
			if i := a.editingKey.Get(); i >= 0 {
				note := func(msg string) { ui.Text(p.tr(msg)).Style(s.TextColor(p.dim), s.FontSize(12)) }
				target := a.cfg.Peek().Gestures.Launch
				if i < keyCount {
					target = a.cfg.Peek().Launch[i]
				}
				a.launchEditor(p, i, target, note, line, option)
				return
			}
		}
		r, c := a.report.Get(), a.cfg.Get()
		if page != "常规" {
			if r != nil {
				a.more(p, page, r, c, line, option, rule)
			} else {
				ui.Text(p.tr("正在读取设备信息…"))
			}
			return
		}
		line("界面语言", func() {
			for _, entry := range []struct {
				lang language
				name string
			}{{chinese, "简体中文"}, {englishUS, "English"}} {
				option(entry.name, entry.name, c.Language == entry.lang, func() { a.configure(func(v *settings) { v.Language = entry.lang }) })
			}
		})
		a.systemOptions(p, c, line, option)
		rule()
		line("Mi 键", func() {
			option("启用 Mi 键", "启用手势", !c.MiDisabled, func() { a.configure(func(c *settings) { c.MiDisabled = !c.MiDisabled }) })
			ui.Text(p.tr("在按键页设置单击、双击和长按动作")).Style(s.TextColor(p.dim))
		})
		line("双击间隔", func() {
			choices("双击", c.DoubleMS, []int{0, 200, 300, 400, 500}, func(c *settings, v int) { c.DoubleMS = v })
		})
		line("长按时长", func() {
			choices("长按", c.HoldMS, []int{0, 300, 400, 600, 800}, func(c *settings, v int) { c.HoldMS = v })
		})
		rule()
		line("外观", func() {
			for _, theme := range []string{"深色", "浅色", "跟随系统"} {
				option(theme, theme, c.Theme == theme, func() { a.configure(func(c *settings) { c.Theme = theme }) })
			}
		})
		line("提示时长", func() {
			choices("提示", c.OSDMS, []int{1500, 2800, 5000}, func(c *settings, v int) { c.OSDMS = v })
			option("预览提示", "预览", false, func() { a.feedback("Xi Control MyGo · 提示预览") })
		})

		ui.Dynamic(func() {
			msg := a.message.Get()
			if msg == "" {
				msg = "高亮表示已选中，修改后自动保存。模拟设置仅本次有效。"
			}
			ui.Text(p.tr(msg)).Tooltip(p.tr(msg)).Style(s.NoWrap(true), s.FontSize(12), s.TextColor(p.dim))
		})
	})
}
