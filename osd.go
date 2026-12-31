package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type osdSettings struct {
	Position, Opacity int
	Fade              bool
	Hidden            [4]bool
}

func (o osdSettings) valid() bool {
	return o.Position >= 0 && o.Position < 9 && o.Opacity >= 30 && o.Opacity <= 100
}

func osdAxis(origin, size, extent, align, margin int) int {
	space := max(0, size-extent)
	margin = min(space/2, margin)
	return origin + [3]int{margin, space / 2, space - margin}[align]
}

func osdIcon(msg string) string {
	for _, item := range [][2]string{
		{"失败", "错误"}, {"不足", "错误"}, {"触摸屏", "touchscreen"}, {"触控板", "touchpad"},
		{"电源", "电池"}, {"电池", "电池"}, {"充电", "电池"}, {"麦克风", "麦克风"}, {"键盘背光", "键盘"}, {"Lock", "键盘"}, {"锁", "键盘"}, {"亮度", "亮度"}, {"音量", "音量"}, {"Hz", "刷新"},
	} {
		if strings.Contains(msg, item[0]) {
			return item[1]
		}
	}
	if _, mode, ok := strings.Cut(msg, "性能模式 · "); ok && icons[mode] != nil {
		return mode
	}
	return "设置"
}

func (a *panel) overlay() func() {
	const w, h = 384, 60
	var osd *mygo.Window
	var timer *time.Timer
	var seq int
	text := ui.NewSignal("")
	stop := func() {
		seq++
		if timer != nil {
			timer.Stop()
		}
	}
	a.notify = func(msg string) {
		if osd == nil {
			osd = mygo.NewWindow(mygo.WindowOptions{
				Title: title + a.lang.Peek().tr(" · 提示"), Width: w, Height: h, Hidden: true, Frameless: true, Transparent: true,
				DisableShadow: true, AlwaysOnTop: true, SkipTaskbar: true, DisableFocus: true, IgnoreMouseEvents: true,
				Content: ui.View(func() {
					ui.Current().Root().Style(s.Background(s.Transparent))
					ui.Dynamic(func() {
						p := a.palette()
						row().Style(s.Background(p.card), s.Radius(16), s.PaddingX(18), s.Height(h), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
							msg := text.Get()
							icon := osdIcon(msg)
							switch icon {
							case "亮度", "音量", "麦克风", "键盘", "刷新", "设置":
								ui.Icon(icons[icon]).Style(s.Width(30), s.Height(30), s.TextColor(p.text))
							default:
								ui.Image(icons[icon]).Style(s.Width(30), s.Height(30))
							}
							ui.Text(p.tr(msg)).Style(s.TextColor(p.text), s.FontSize(14), s.Shrink(1))
							if (icon == "亮度" || icon == "音量") && strings.HasSuffix(msg, "%") {
								if percent, err := strconv.Atoi(msg[strings.LastIndex(msg, " ")+1 : len(msg)-1]); err == nil {
									ui.Spacer()
									ui.Box().Style(s.Width(140), s.Height(7), s.Radius(4), s.Background(p.border)).Children(func() {
										ui.Box().Style(s.Width(float32(bound(percent, 0, 100))*1.4), s.Height(7), s.Radius(4), s.Background(blue))
									})
								}
							}
						})
					})
				}),
			})
		}
		stop()
		id := seq
		cfg := a.cfg.Peek()
		pos := cfg.OSD.Position
		opacity := float64(cfg.OSD.Opacity) / 100
		osd.SetTitle(title + a.lang.Peek().tr(" · 提示"))
		text.Set(msg)
		wa := currentDisplay().WorkArea
		osd.SetPosition(osdAxis(wa.X, wa.Width, w, pos%3, 24), osdAxis(wa.Y, wa.Height, h, pos/3, 56))
		osd.SetOpacity(opacity)
		osd.ShowInactive()
		// Measure fade against the deadline so slow frames cannot prolong a toast.
		end := time.Now().Add(time.Duration(cfg.OSDMS) * time.Millisecond)
		fade := time.Duration(0)
		if cfg.OSD.Fade {
			fade = 180 * time.Millisecond
		}
		var tick func()
		tick = func() {
			a.post(func() {
				if id != seq || !a.running {
					return
				}
				remaining := time.Until(end)
				if remaining <= 0 || fade == 0 {
					osd.Hide()
					return
				}
				osd.SetOpacity(opacity * min(1, float64(remaining)/float64(fade)))
				timer = time.AfterFunc(min(remaining, 16*time.Millisecond), tick)
			})
		}
		timer = time.AfterFunc(time.Until(end)-fade, tick)
	}
	return stop
}
