package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const width, height = 588, 404

type palette struct {
	language
	card, cell, hover, border, text, dim s.Color
}

var (
	dark    = palette{chinese, s.Hex("#1c1c1e"), s.Hex("#2a2a2d"), s.Hex("#343438"), s.Hex("#46464a"), s.Hex("#eeeeee"), s.Hex("#aaaab0")}
	bright  = palette{chinese, s.Hex("#f3f3f5"), s.Hex("#e8e8ec"), s.Hex("#dedee3"), s.Hex("#c8c8cd"), s.Hex("#1a1a1a"), s.Hex("#606066")}
	blue    = s.Hex("#5aaaff")
	green   = s.Hex("#34c759")
	accents = map[string]s.Color{"节能": green, "静音": s.Hex("#7da0b9"), "均衡": s.Hex("#26c6da"), "智能": blue, "高性能": s.Hex("#ff9500"), "全速": s.Hex("#ff5252")}
)

func row() ui.Element {
	return ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
}

func (p palette) button(label string, fn func()) ui.Element {
	return ui.ButtonBase().Label(p.tr(label)).OnClick(fn).Style(
		s.Radius(11), s.Cursor(s.CursorPointer), s.TextColor(p.text),
		s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Hover(s.Background(p.hover)), s.FocusVisible(s.BorderColor(blue)))
}

func (p palette) tool(icon, label string, fn func()) {
	p.button(label, fn).Tooltip(p.tr(label)).Style(s.Width(28), s.Height(28), s.Radius(7)).Children(func() {
		ui.Icon(icons[icon]).Style(s.Width(18), s.Height(18), s.TextColor(p.dim))
	})
}

func (a *panel) view() {
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.details.Peek() {
			a.togglePage()
		} else {
			a.hide()
		}
	})
	ui.Dynamic(func() {
		p := a.palette()
		r := a.report.Get()
		source := a.source.Get()
		detail := a.details.Get()
		ui.Column().FocusGroup(ui.Horizontal|ui.Vertical).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 18), s.Radius(20),
			s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.border), s.TextColor(p.text),
			s.Justify(s.SpaceBetween), s.FontSize(13)).Children(func() {
			row().Children(func() {
				heading := "快速设置"
				if detail {
					p.tool("返回", "返回快速设置", a.togglePage)
					heading = "硬件报告"
				}
				ui.Text(p.tr(heading)).Style(s.FontSize(18), s.FontWeight(s.Bold))
				tag, tint := "本机只读", blue
				if a.writable() {
					tag, tint = "本机控制", green
				}
				if a.busy.Get() {
					tag = "核对中"
				}
				if source != hw.Live {
					tag, tint = "模拟 · "+source.Label(), s.Hex("#ffad42")
				}
				ui.Text(p.tr(tag)).Style(s.Padding(4, 8), s.FontSize(11), s.Radius(7), s.Background(p.card.Mix(tint, 0.16)))
				ui.Spacer()
				p.tool("监视器", "打开监视器", a.monitor.open)
				p.tool("设置", "设置", func() {
					if a.openSettings != nil {
						a.openSettings()
					}
				})
				p.tool("主题", "切换主题", func() {
					a.configure(func(c *settings) {
						if a.light.Peek() {
							c.Theme = "深色"
						} else {
							c.Theme = "浅色"
						}
					})
				})
				p.tool("刷新", "重新检测", func() { a.scan(source) })
				if detail {
					if r != nil {
						p.tool("复制", "复制 JSON 报告", func() {
							a.copyText(string(r.JSON()))
							a.message.Set("报告已复制到剪贴板")
						})
					}
				} else {
					p.button("硬件报告", a.togglePage).Style(s.Height(28), s.Gap(4), s.PaddingX(6)).Children(func() {
						ui.Icon(icons["报告"]).Style(s.Width(16), s.Height(16), s.TextColor(p.dim))
						ui.Text(p.tr("硬件报告")).Style(s.TextColor(p.dim))
					})
				}
				p.tool("关闭", "收起到托盘", a.hide)
			})
			switch {
			case r == nil:
				ui.Text(p.tr("正在读取设备信息…")).Style(s.AlignSelf(s.Center), s.TextColor(p.dim), s.FontSize(16))
			case detail:
				reportView(p, r)
			default:
				a.controls(p, r)
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(11)).Children(func() {
				if r != nil {
					row().Children(func() {
						msg := a.hint(r)
						ui.Text(p.tr(msg)).Tooltip(p.tr(msg)).Style(s.NoWrap(true), s.Shrink(1), s.TextColor(p.dim), s.FontSize(12))
						ui.Spacer()
						ui.Text(r.Time.Format("15:04:05")).Style(s.TextColor(p.dim), s.FontSize(12))
					})
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.border))
				row().Children(func() {
					ui.Text(p.tr("数据源")).Style(s.TextColor(p.dim), s.FontSize(12))
					for _, sc := range hw.Scenarios {
						bg, color := p.cell, p.dim
						if source == sc {
							bg, color = p.card.Mix(blue, 0.25), p.text
						}
						p.button(sc.Label(), func() { a.scan(sc) }).Style(s.Width(0), s.Grow(1), s.Radius(8), s.Height(30), s.Background(bg)).Children(func() {
							ui.Text(p.tr(sc.Label())).Style(s.TextColor(color), s.FontSize(12))
						})
					}
				})
			})
		})
	})
}

func (a *panel) controls(p palette, r *hw.Report) {
	f := r.Firmware
	cfg := a.cfg.Get()
	modes := cfg.visible(r, supply(r))
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		row().Children(func() {
			for _, mode := range modes {
				bg, border, fg, alpha := p.cell, s.Transparent, p.dim, 0.62
				if f.Mode == mode {
					border = accents[mode]
					bg = p.cell.Mix(border, 0.19)
					fg = p.text
					alpha = 1
				}
				p.button(mode, func() { a.dispatch(mode) }).Style(s.Direction(s.Vertical), s.Height(99), s.Width(0), s.Grow(1), s.Gap(16), s.Background(bg), s.BorderColor(border)).Children(func() {
					ui.Image(icons[mode]).Style(s.Width(35), s.Height(35), s.Opacity(alpha))
					ui.Text(p.tr(mode)).Style(s.TextColor(fg), s.FontSize(14))
				})
			}
		})
		row().Children(func() {
			charge := "电池充电"
			if f.LimitState == hw.OK && f.Limit != cfg.Threshold && f.Limit != 100 {
				charge += " · 上限 " + f.LimitLabel()
			}
			ui.Text(p.tr(charge)).Style(s.TextColor(p.dim))
			ui.Text(p.tr(r.Battery())).Style(s.TextColor(p.dim), s.FontSize(12))
			if badge := chargerBadge(r, cfg.WeakWatts); badge != "" {
				tint := p.dim
				if badge == "!" {
					tint = s.Hex("#ed5255")
				}
				ui.Text(p.tr(badge)).Tooltip(p.tr(charger(f, cfg.WeakWatts))).Style(s.TextColor(p.card), s.Background(tint), s.Radius(8), s.Padding(1, 5), s.FontSize(11), s.FontWeight(s.Bold))
			}
			ui.Spacer()
			ui.Text(p.tr("性能模式 · " + f.ModeLabel())).Style(s.TextColor(p.dim))
		})
		row().Children(func() {
			a.chargeControl(p, f)
			for _, d := range []struct{ kind, name string }{{"touchscreen", "触摸屏"}, {"touchpad", "触控板"}} {
				if !cfg.showDevice(r, d.kind) {
					continue
				}
				status := r.DeviceStatus(d.kind)
				bg := p.cell
				if status == "已开启" {
					bg = p.cell.Mix(blue, 0.16)
				}
				p.button(d.name, func() { a.dispatch(d.kind) }).Style(s.Grow(1), s.Width(0), s.Height(47), s.Background(bg), s.Gap(9)).Children(func() {
					ui.Image(icons[d.kind]).Style(s.Width(28), s.Height(28))
					ui.Column().Children(func() {
						ui.Text(p.tr(d.name))
						ui.Text(p.tr(status)).Style(s.FontSize(11), s.TextColor(p.dim))
					})
				})
			}
		})
		row().Children(func() {
			action := func(label, name string, active bool) {
				bg, fg := p.cell, p.dim
				if active {
					bg = p.cell.Mix(blue, 0.22)
					fg = p.text
				}
				p.button(label, func() { a.dispatch(name) }).Style(s.Height(36), s.Width(0), s.Grow(1), s.Background(bg), s.Radius(9)).Children(func() { ui.Text(p.tr(label)).Style(s.TextColor(fg), s.FontSize(12)) })
			}
			if f.LimitState == hw.OK {
				label := "出行充电"
				if cfg.Traveling {
					label = "取消出行"
				}
				action(label, "出行", cfg.Traveling)
			}
			if !cfg.HideAwake {
				action("保持唤醒", "唤醒", a.state.Awake)
			}
			action("关闭屏幕", "熄屏", false)
			if !cfg.HideRate && len(r.Display.Rates) > 1 {
				action(fmt.Sprintf("自动 · %d Hz", r.Display.Hz), "自动刷新率", cfg.AutoRate)
			}
		})
	})
}

func (a *panel) chargeControl(p palette, f hw.Firmware) {
	if f.LimitState != hw.OK {
		p.button("充电上限", a.togglePage).Style(s.Width(204), s.Height(47), s.Background(p.cell), s.Radius(24)).Children(func() {
			ui.Text(p.tr("上限 · " + f.LimitLabel())).Style(s.TextColor(p.dim))
		})
		return
	}
	limit := a.cfg.Get().Threshold
	for _, n := range []int{limit, 100} {
		action := "保护"
		if n == 100 {
			action = "充满"
		}
		text := fmt.Sprintf("%d%%", n)
		bg, fg := p.cell, p.dim
		if n == f.Limit {
			bg, fg = green, s.Hex("#102b18")
		}
		p.button(action, func() { a.dispatch(action) }).Tooltip(p.tr("充电上限 · "+f.LimitLabel())).Style(s.Width(98), s.Height(47), s.Radius(24), s.Background(bg)).Children(func() {
			ui.Text(p.tr(text)).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(fg))
		})
	}
}

func reportView(p palette, r *hw.Report) {
	virtual := 0
	for _, dev := range r.Devices {
		if dev.Virtual {
			virtual++
		}
	}
	hid := fmt.Sprintf("%d 个候选 · %d 虚拟", len(r.Devices), virtual)
	if r.HID != hw.OK {
		hid = r.HID.String()
	}
	model := strings.TrimSpace(r.Model + "  " + r.Board)
	type pair struct{ key, val string }
	rows := [][2]pair{
		{{"设备", model}, {"BIOS", r.BIOS}},
		{{"MIFS 格式", r.Firmware.Dialect}, {"性能模式", r.Firmware.ModeLabel()}},
		{{"电池", r.Battery()}, {"充电上限", r.Firmware.LimitLabel()}},
		{{"活动内屏", r.Panel.String()}, {"背光调节", r.Brightness.String()}},
		{{"环境光", r.Light.String()}, {"ACPI 温区", r.Temperature.String()}},
		{{"触摸屏", r.DeviceStatus("touchscreen")}, {"触控板", r.DeviceStatus("touchpad")}},
		{{"HID", hid}, {"系统查询", fmt.Sprintf("%d 项异常", len(r.Issues))}},
	}
	ui.Column().Style(s.Width(s.Fill), s.Background(p.cell), s.Radius(12), s.Padding(10, 14), s.Gap(6)).Children(func() {
		for _, line := range rows {
			row().Children(func() {
				for _, item := range line {
					val := item.val
					if val == "" {
						val = "—"
					}
					ui.Row().Style(s.Width(0), s.Grow(1), s.Align(s.Center)).Children(func() {
						ui.Text(p.tr(item.key)).Style(s.Width(86), s.TextColor(p.dim), s.FontSize(12))
						tip := val
						if item.key == "系统查询" && len(r.Issues) > 0 {
							tip = strings.Join(r.Issues, " · ")
						}
						ui.Text(p.tr(val)).Style(s.FontSize(12), s.NoWrap(true), s.Shrink(1)).Tooltip(p.tr(tip))
					})
				}
			})
		}
	})
}
