package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func (a *panel) gesturePage(p palette, r *hw.Report, c settings, tab string, line func(string, func()), option func(string, string, bool, func()), note func(string), rule func()) {
	d, _ := padDevice(r)
	sim := a.source.Get() != hw.Live
	info := r.Touchpad
	g := c.Gestures
	f := a.forceSettings(d)
	edit := func(change func(*padSettings)) {
		a.configure(func(cfg *settings) { change(&cfg.Gestures) })
	}
	field := func(name string, key hw.ForceField, levels []int, labels []string) {
		line(name, func() {
			for i, v := range levels {
				option(name+labels[i], labels[i], f.Value(key) == v, func() { a.changeForce(key, v, "") })
			}
			if !slices.Contains(levels, f.Value(key)) {
				ui.Text(p.tr(fmt.Sprintf("当前 %d", f.Value(key)))).Style(s.TextColor(p.dim))
			}
		})
	}
	read := func() {
		line("设备设置", func() {
			option("读取振感", "读取设置", false, a.readForce)
			if f.Pressure == 0 {
				ui.Text(p.tr("读取后可调整，修改会保存到设备。")).Style(s.TextColor(p.dim), s.FontSize(12))
			}
		})
	}
	if tab == "滑动" {
		line("边缘调节", func() {
			option("边缘滑动", "启用", g.Edges, func() {
				if !sim && !g.Edges && !a.writable() {
					a.feedback("请以管理员身份启用手势")
					return
				}
				edit(func(v *padSettings) { v.Edges = !v.Edges })
			})
			option("交换左右", "交换左右", g.Swap, func() { edit(func(v *padSettings) { v.Swap = !v.Swap }) })
			option("级别提示", "级别提示", g.ShowLevel, func() { edit(func(v *padSettings) { v.ShowLevel = !v.ShowLevel }) })
		})
		line("单侧宽度", func() {
			for _, v := range curtainSizes {
				label := fmt.Sprintf("%d mm", v)
				option("宽度"+label, label, g.StripMM == v, func() { edit(func(c *padSettings) { c.StripMM = v }) })
			}
		})
		line("灵敏度", func() {
			for i, name := range []string{"快", "标准", "慢"} {
				option("灵敏度"+name, name, g.Swipes == i+1, func() { edit(func(c *padSettings) { c.Swipes = i + 1 }) })
			}
			ui.Text(p.tr(fmt.Sprintf("约 %d 次完整滑动调满", g.Swipes))).Style(s.FontSize(12), s.TextColor(p.dim))
		})
		a.padPreview(p, g, info, sim)
		if sim {
			note("启用后在蓝色区域按住并上下拖动试用。所有调节只在模拟器内生效。")
		} else {
			note("单指从边缘起滑，上滑增加。双指、手掌和中途移入不触发。")
		}
		if info.Haptic {
			rule()
			line("滑动振感", func() {
				option("每档振动", "启用", g.Pulses, func() { edit(func(v *padSettings) { v.Pulses = !v.Pulses }) })
				for _, ms := range []int{50, 100, 250} {
					label := fmt.Sprintf("%d ms", ms)
					option("间隔"+label, label, g.PulseMS == ms, func() { edit(func(v *padSettings) { v.PulseMS = ms }) })
				}
			})
			if f.Slide == 0 {
				read()
			} else {
				field("滑动强度", hw.SlideStrength, []int{40, 60, 80}, []string{"轻", "中", "强"})
			}
		}
		return
	}
	if !sim {
		if g.Heavy != "无动作" {
			line("当前重按", func() {
				ui.Text(p.tr(g.Heavy)).Style(s.TextColor(p.dim))
				option("停止重按", "仅停止监听", false, func() {
					edit(func(v *padSettings) { v.Heavy = "无动作" })
				})
			})
		}
		read()
	}
	if f.Pressure == 0 {
		note("本机设置需管理员权限。读取操作不会更改振感或按压力度。")
		return
	}
	field("点击振感", hw.Vibration, []int{56, 80, 104}, []string{"轻", "中", "强"})
	field("按压力度", hw.ClickPressure, []int{100, 125, 140}, []string{"轻 · 100", "标准 · 125", "重 · 140"})
	note("点击振感、按压力度和滑动强度分别保存。调整后会回读设备确认。")
	if !info.Raw || !info.Pressure {
		return
	}
	rule()
	line("单指重按", func() {
		choices := append([]string{"右击", "中击", "双击"}, c.availableActions()...)
		choose(p, "重按动作", c.activeAction(g.Heavy), choices, func(name string) { a.changeForce(hw.HeavyFeedback, 0, name) })
		if g.Heavy == "自定义启动" {
			option("编辑重按", "编辑目标", false, func() { a.editingKey.Set(keyCount) })
		}
	})
	note("单次接触只触发一次。选择鼠标动作后，会短暂等待重按，再决定是否送出左击。")
	if sim {
		line("模拟按压", func() {
			for _, kind := range []string{"轻按", "重按", "拖动"} {
				option("模拟"+kind, kind, false, func() { a.demoPress(kind) })
			}
		})
	} else if (g.Heavy == "无动作") != (f.Heavy == 2) {
		line("反馈不同步", func() {
			option("同步重按", "按当前动作同步设备", false, func() { a.changeForce(hw.HeavyFeedback, 0, g.Heavy) })
		})
	}
	note("重按反馈随动作开关写入触控板。选择无动作会关闭重按反馈并释放对应监听。")
}
func (a *panel) demoPress(kind string) {
	if a.source.Peek() == hw.Live {
		return
	}
	opt := a.cfg.Peek().Gestures.effective(a.report.Peek().Touchpad)
	var recognizer hw.PadGesture
	finger := hw.Contact{ID: 1, X: .5, Y: .5, Pressure: 125}
	recognizer.Update([]hw.Contact{finger}, opt, 139)
	if kind == "拖动" {
		finger.X = .8
	}
	if kind != "轻按" {
		finger.Pressure = 600
	}
	step := recognizer.Update([]hw.Contact{finger}, opt, 139)
	if step.Heavy {
		a.heavyPress()
	} else {
		a.message.Set("模拟 · " + kind + "未触发重按动作")
	}
}

func (a *panel) padPreview(p palette, g padSettings, info hw.PadInfo, sim bool) {
	width := info.WidthMM
	if width == 0 {
		width = 140
	}
	const w, h = 296, 126
	var drag bool
	var gesture hw.PadGesture
	left, right := "亮度", "音量"
	if g.Swap {
		left, right = right, left
	}
	row().Style(s.Justify(s.Center), s.Gap(20)).Children(func() {
		label := func(axis string) {
			ui.Column().Style(s.Gap(6), s.Align(s.Center), s.Width(85)).Children(func() {
				ui.Text(p.tr(axis)).Style(s.TextColor(p.dim))
				p.dynamic(func() string {
					if !sim {
						return "↑   ↓"
					}
					i := 0
					if axis == "音量" {
						i = 1
					}
					return fmt.Sprintf("%d%%", a.pad.levels.Get()[i])
				}).Style(s.FontWeight(s.Bold), s.FontSize(18))
			})
		}
		label(left)
		strip := float32(w*g.StripMM) / float32(width)
		bg := p.cell.Mix(blue, .16)
		if g.Edges {
			bg = p.cell.Mix(blue, .55)
		}
		pad := ui.Box().Label(p.tr("滑动预览")).Style(s.Width(w), s.Height(h), s.Background(p.cell), s.Radius(12), s.BorderWidth(1), s.BorderColor(p.border), s.Align(s.Center), s.Justify(s.Center))
		pad.Draw(func(b *ui.Painter, area ui.Rect) {
			for _, x := range []float32{area.X + 3, area.X + area.W - strip - 3} {
				b.Fill(ui.Rect{X: x, Y: area.Y + 3, W: strip, H: area.H - 6}, bg, 8)
				mid := x + strip/2
				for _, dir := range []float32{-1, 1} {
					y := area.Y + h/2 + dir*13
					var arrow ui.Path
					arrow.MoveTo(mid-5, y)
					arrow.LineTo(mid, y+dir*5)
					arrow.LineTo(mid+5, y)
					b.StrokePath(&arrow, 2, p.text)
				}
			}
		})
		pad.Children(func() { ui.Text(p.tr(fmt.Sprintf("%d mm  ·  %d mm", g.StripMM, g.StripMM))).Style(s.TextColor(p.dim)) })
		if sim && g.Edges {
			pad.OnPointer(func(e ui.PointerEvent) {
				switch e.Kind {
				case ui.PointerPress:
					drag = true
					gesture = hw.PadGesture{}
				case ui.PointerMove:
					if !drag {
						return
					}
				case ui.PointerRelease, ui.PointerCancel:
					drag = false
					return
				default:
					return
				}
				event := gesture.Update([]hw.Contact{{ID: 1, X: float64(e.X) / w, Y: float64(e.Y) / h}}, g.effective(info), width)
				if event.Delta != 0 {
					i := 0
					if event.Axis == "音量" {
						i = 1
					}
					a.showPadLevel(event.Axis, bound(a.pad.levels.Peek()[i]+event.Delta, 0, 100))
				}
			})
		}
		label(right)
	})
}
