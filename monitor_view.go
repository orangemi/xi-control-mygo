package main

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func chart(h *series, name, sensor string, color, border s.Color, height int) {
	ui.Box().Style(s.Width(s.Fill), s.Height(float32(height))).Draw(func(p *ui.Painter, box ui.Rect) {
		bottom := box.Y + box.H - 2
		for _, fraction := range []float32{0, .5, 1} {
			y := bottom - fraction*(box.H-4)
			p.Line(box.X, y, box.X+box.W, y, 1, border)
		}
		// Preserve gaps in sensor coverage. Battery power is signed, with zero
		// in the middle of a symmetric scale.
		span := 100.0
		if name == "电池" {
			span = 10
			for _, m := range h.values {
				if v := m.BatteryWatts; v != nil {
					span = max(span, math.Ceil(math.Abs(*v)/10)*10)
				}
			}
		}
		var points [][2]float32
		flush := func() {
			if len(points) > 1 {
				p.StrokePolyline(points, 2, color)
			}
			if n := len(points); n > 0 {
				last := points[n-1]
				p.Fill(ui.Rect{X: last[0] - 3, Y: last[1] - 3, W: 6, H: 6}, color, 3)
			}
			points = points[:0]
		}
		for i, m := range h.values {
			v, _ := reading(m, name, sensor)
			if v == nil {
				flush()
				continue
			}
			fraction := *v / span
			if name == "电池" {
				fraction = .5 + .5*fraction
			}
			x := box.X + 3 + (box.W-6)*float32(i+maxSamples-len(h.values))/(maxSamples-1)
			y := bottom - (box.H-4)*float32(min(1, max(0, fraction)))
			points = append(points, [2]float32{x, y})
		}
		flush()
	})
}

func metricDetail(m hw.Metrics, name, sensor string) string {
	var mhz, watts *float64
	switch name {
	case "CPU":
		mhz, watts = m.CPUMHz, m.CPUWatts
	case "GPU":
		mhz, watts = m.GPUMHz, m.GPUWatts
	case "电池":
		if m.BatteryWatts != nil {
			if *m.BatteryWatts > 0 {
				return "充电"
			}
			if *m.BatteryWatts < 0 {
				return "放电"
			}
			return "空闲"
		}
	case "温度":
		return strings.Split(labelOr(sensor, "热点"), " · ")[0]
	}
	var pieces []string
	if mhz != nil {
		pieces = append(pieces, fmt.Sprintf("%.2f GHz", *mhz/1000))
	}
	if watts != nil {
		pieces = append(pieces, fmt.Sprintf("%.1f W", *watts))
	}
	return strings.Join(pieces, " · ")
}

func (d *dashboard) view() {
	a := d.app
	ui.Shortcut(0, ui.KeyEscape, func() {
		if d.window != nil {
			d.window.Close()
		}
	})
	ui.Dynamic(func() {
		p := a.palette()
		prefs := a.cfg.Get().Meters
		h := d.history.Get()
		m := h.last()
		layout := prefs.Layout
		sensor := prefs.Sensor
		source := a.source.Get()
		interact := func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress {
				return
			}
			if ev.Button == 1 && d.window != nil {
				d.menu().Popup(d.window)
				return
			}
			if ev.Button == 0 && ev.Clicks == 2 {
				a.configure(func(c *settings) { c.Meters.Layout = (layout + 1) % 3 })
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.card), s.TextColor(p.text), s.FontSize(13), s.Padding(12, 16), s.Justify(s.SpaceBetween)).Children(func() {
			row().Children(func() {
				name := "本机"
				if source != hw.Live {
					name = "模拟 · " + source.Label()
				}
				ui.Text(p.tr(name)).Style(s.TextColor(p.dim), s.FontSize(12))
				if layout != 2 {
					label := "等待读数"
					if !m.At.IsZero() {
						label = m.At.Format("15:04:05")
					}
					ui.Text(p.tr(fmt.Sprintf("%s   ·   %d 秒", label, prefs.Seconds))).Style(s.FontSize(11), s.TextColor(p.dim))
				}
				ui.Spacer()
				for i, name := range layoutNames {
					bg := p.cell
					if i == layout {
						bg = p.cell.Mix(blue, .26)
					}
					p.button(name, func() { a.configure(func(c *settings) { c.Meters.Layout = i }) }).Style(s.Height(27), s.PaddingX(9), s.Background(bg), s.Radius(7)).Children(func() { ui.Text(p.tr(name)).Style(s.FontSize(12)) })
				}
			})
			if layout == 2 {
				name := prefs.Metric
				color := meterColor(p, m, name, sensor)
				ui.Column().OnPointer(interact).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					row().Children(func() {
						ui.Text(p.tr(name)).Style(s.FontSize(16), s.FontWeight(s.Bold))
						ui.Spacer()
						ui.Text(p.tr(meterText(m, name, sensor))).Style(s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(color))
					})
					chart(h, name, sensor, color, p.cell, 46)
				})
				return
			}
			if layout == 1 {
				row().Children(func() {
					for _, name := range meterNames {
						color := meterColor(p, m, name, sensor)
						ui.Column().OnPointer(interact).Style(s.Grow(1), s.Width(0), s.Gap(5)).Children(func() {
							ui.Text(p.tr(name)).Style(s.FontSize(11), s.TextColor(p.dim))
							ui.Text(p.tr(meterText(m, name, sensor))).Style(s.FontSize(13), s.TextColor(color), s.FontWeight(s.Bold))
							chart(h, name, sensor, color, p.cell, 16)
						})
					}
				})
				return
			}
			for i := 0; i < len(meterNames); i += 2 {
				row().Children(func() {
					for _, name := range meterNames[i : i+2] {
						color := meterColor(p, m, name, sensor)
						ui.Column().OnPointer(interact).Style(s.Width(0), s.Grow(1), s.Height(109), s.Padding(9, 12), s.Radius(12), s.Background(p.cell), s.Justify(s.SpaceBetween)).Children(func() {
							row().Children(func() {
								ui.Text(p.tr(name)).Style(s.FontSize(13), s.FontWeight(s.Bold))
								ui.Spacer()
								ui.Text(p.tr(metricDetail(m, name, sensor))).Style(s.FontSize(11), s.Shrink(1), s.NoWrap(true), s.TextColor(p.dim))
							})
							ui.Text(p.tr(meterText(m, name, sensor))).Style(s.TextColor(color), s.FontWeight(s.Bold), s.FontSize(20))
							chart(h, name, sensor, color, p.cell.Mix(p.border, .6), 37)
						})
					}
				})
			}
			row().Style(s.TextColor(p.dim), s.FontSize(11)).Children(func() {
				power := "充电器 —"
				if r := a.report.Get(); r != nil && r.Online != nil {
					if !*r.Online {
						power = "电池供电"
					} else {
						power = charger(r.Firmware, a.cfg.Get().WeakWatts)
					}
				}
				ui.Text(p.tr(power))
				ui.Spacer()
				ui.Text(p.tr("双击图表切换视图 · 右键选择指标"))
			})
		})
	})
}
