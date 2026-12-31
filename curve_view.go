package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func (a *panel) curveView(p palette) {
	const w, h = 570, 254
	const pad = 14
	x := func(lux int) float32 { return pad + (w-2*pad)*float32(math.Log1p(float64(lux))/math.Log1p(100000)) }
	y := func(level int) float32 { return h - pad - (h-2*pad)*float32(level)/100 }
	current := func() curve { return a.cfg.Peek().Curves[a.curveSource.Peek()] }
	save := func(q curve, i int) {
		if !q.valid() {
			return
		}
		a.configure(func(c *settings) { c.Curves[a.curveSource.Peek()] = q })
		a.selected.Set(bound(i, 0, q.N-1))
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.card), s.TextColor(p.text), s.Justify(s.SpaceBetween), s.FontSize(13)).Children(func() {
		row().Children(func() {
			ui.Text(p.tr("感光亮度曲线")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			ui.Spacer()
			p.dynamic(func() string {
				if a.source.Get() != hw.Live {
					return "模拟 · 仅本次有效"
				}
				if r := a.report.Get(); r != nil && r.Lux != nil {
					return fmt.Sprintf("当前 %.1f lux", *r.Lux)
				}
				return "暂无环境光读数"
			}).Style(s.TextColor(p.dim))
		})
		ui.Dynamic(func() {
			row().Children(func() {
				for i, name := range []string{"电池曲线", "接电曲线"} {
					bg := p.cell
					if i == a.curveSource.Get() {
						bg = p.card.Mix(blue, .25)
					}
					p.button(name, func() { a.curveSource.Set(i); a.selected.Set(0) }).Style(s.Height(32), s.PaddingX(16), s.Background(bg)).Children(func() { ui.Text(p.tr(name)) })
				}
				ui.Spacer()
				p.button("重置曲线", func() { save(standardCurve(), 0) }).Style(s.Height(32), s.PaddingX(12), s.Background(p.cell)).Children(func() { ui.Text(p.tr("重置曲线")) })
			})
		})
		graph := ui.Box().Style(s.Width(w), s.Height(h), s.Background(p.cell), s.Radius(12), s.FocusVisible(s.BorderColor(blue), s.BorderWidth(1))).Focusable().Label(p.tr("亮度曲线"))
		dragging := false
		var draft curve
		graph.Draw(func(b *ui.Painter, r ui.Rect) {
			q := current()
			if dragging {
				q = draft
			}
			for _, level := range []int{0, 25, 50, 75, 100} {
				b.Line(r.X+pad, r.Y+y(level), r.X+w-pad, r.Y+y(level), 1, p.border)
			}
			for _, lux := range []int{0, 10, 100, 1000, 10000, 100000} {
				b.Line(r.X+x(lux), r.Y+pad, r.X+x(lux), r.Y+h-pad, 1, p.border)
			}
			var points [][2]float32
			for t := 0; t <= w-2*pad; t += 2 {
				lux := math.Expm1(math.Log1p(100000) * float64(t) / (w - 2*pad))
				points = append(points, [2]float32{r.X + pad + float32(t), r.Y + h - pad - (h-2*pad)*float32(q.interpolate(lux))/100})
			}
			b.StrokePolyline(points, 2, blue)
			for i, v := range q.Points[:q.N] {
				px, py := r.X+x(v.Lux), r.Y+y(v.Level)
				color := blue
				if i == a.selected.Peek() {
					color = green
				}
				b.Fill(ui.Rect{X: px - 6, Y: py - 6, W: 12, H: 12}, color, 6)
			}
		}).OnPointer(func(ev ui.PointerEvent) {
			if a.busy.Peek() {
				dragging = false
				return
			}
			q := current()
			lux := int(math.Round(math.Expm1(math.Log1p(100000) * float64(ev.X-pad) / (w - 2*pad))))
			v := point{bound(lux, 0, 100000), bound(int(math.Round(float64(h-pad-ev.Y)*100/(h-2*pad))), 0, 100)}
			switch ev.Kind {
			case ui.PointerPress:
				graph.Focus()
				i := 0
				distance := math.Inf(1)
				for j, node := range q.Points[:q.N] {
					d := math.Hypot(float64(x(node.Lux)-ev.X), float64(y(node.Level)-ev.Y))
					if d < distance {
						i = j
						distance = d
					}
				}
				if ev.Button == 1 {
					if distance > 18 {
						return
					}
					q.remove(i)
					save(q, i)
					return
				}
				if ev.Clicks >= 2 {
					if j := q.insert(v); j >= 0 {
						save(q, j)
					}
					return
				}
				a.selected.Set(i)
				draft = q
				dragging = distance <= 18
			case ui.PointerMove:
				if dragging {
					draft.move(a.selected.Peek(), v)
				}
			case ui.PointerRelease:
				if dragging {
					dragging = false
					save(draft, a.selected.Peek())
				}
			case ui.PointerCancel:
				dragging = false
			}
			graph.Repaint()
		}).OnKey(func(ev ui.KeyEvent) bool {
			q := current()
			i := bound(a.selected.Peek(), 0, q.N-1)
			v := q.Points[i]
			switch ev.Key {
			case ui.KeyLeft, ui.KeyRight:
				step := 1
				if ev.Key == ui.KeyLeft {
					step = -1
				}
				if ev.Mods&ui.Shift == 0 {
					a.selected.Set(bound(i+step, 0, q.N-1))
					return true
				}
				v.Lux += step * max(1, v.Lux/10)
				q.move(i, v)
			case ui.KeyUp, ui.KeyDown:
				if ev.Key == ui.KeyUp {
					v.Level++
				} else {
					v.Level--
				}
				q.move(i, v)
			case ui.KeyDelete, ui.KeyBackspace:
				q.remove(i)
			case ui.KeyInsert:
				next := 100000
				if i+1 < q.N {
					next = q.Points[i+1].Lux
				}
				v.Lux = (v.Lux + next) / 2
				if j := q.insert(v); j >= 0 {
					i = j
				}
			default:
				return false
			}
			save(q, i)
			return true
		})
		row().Style(s.Justify(s.SpaceBetween)).Children(func() {
			for _, v := range []string{"0", "10", "100", "1k", "10k", "100k lux"} {
				ui.Text(p.tr(v)).Style(s.TextColor(p.dim), s.FontSize(11))
			}
		})
		p.dynamic(func() string {
			q := a.cfg.Get().Curves[a.curveSource.Get()]
			i := bound(a.selected.Get(), 0, q.N-1)
			graph.Repaint()
			return fmt.Sprintf("控制点 %d / %d      %d lux     亮度 %d%%", i+1, q.N, q.Points[i].Lux, q.Points[i].Level)
		})
		ui.Text(p.tr("拖动调整，双击添加，右键删除。每条曲线保留 2 至 12 个点。")).Style(s.TextColor(p.dim))
		ui.Text(p.tr("← → 选择，Shift + ← → 调光照，↑ ↓ 调亮度，Insert 添加，Delete 删除。")).Style(s.TextColor(p.dim))
	})
}
