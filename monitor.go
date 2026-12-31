package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const maxSamples = 60

type meterPreferences struct {
	Layout         int
	Metric, Sensor string
	Seconds        int
	Tray, Placed   bool
	X, Y           int
}

func defaultMeters() meterPreferences { return meterPreferences{Seconds: 2, Metric: "CPU"} }
func (p meterPreferences) valid() bool {
	return p.Seconds >= 1 && p.Seconds <= 60 && p.Layout >= 0 && p.Layout < len(layoutNames) && slices.Contains(meterNames, p.Metric)
}

var meterNames = []string{"CPU", "内存", "GPU", "NPU", "电池", "温度"}
var layoutNames = []string{"曲线", "紧凑", "大字"}
var meterColors = map[string]s.Color{"CPU": blue, "内存": s.Hex("#b593f8"), "GPU": s.Hex("#44c6cb"), "NPU": s.Hex("#e388b3"), "电池": green, "温度": s.Hex("#efa044")}

func reading(m hw.Metrics, name, sensor string) (*float64, string) {
	switch name {
	case "CPU":
		return m.CPU, "%"
	case "内存":
		return m.Memory, "%"
	case "GPU":
		return m.GPU, "%"
	case "NPU":
		return m.NPU, "%"
	case "温度":
		return m.Temperature(sensor), "°C"
	case "电池":
		return m.BatteryWatts, "W"
	}
	return nil, ""
}
func meterText(m hw.Metrics, name, sensor string) string {
	value, unit := reading(m, name, sensor)
	if value == nil {
		return "—"
	}
	if name == "电池" && *value != 0 {
		return fmt.Sprintf("%+.1f W", *value)
	}
	return fmt.Sprintf("%.1f %s", *value, unit)
}
func meterColor(p palette, m hw.Metrics, name, sensor string) s.Color {
	v, _ := reading(m, name, sensor)
	if v == nil {
		return p.dim
	}
	if name == "温度" && *v >= 85 {
		return s.Hex("#ff5b58")
	}
	color := meterColors[name]
	if p.card == bright.card {
		return color.Mix(p.text, .32)
	}
	return color
}

type series struct{ values []hw.Metrics }

func (h series) last() hw.Metrics {
	if len(h.values) == 0 {
		return hw.Metrics{}
	}
	return h.values[len(h.values)-1]
}
func (h series) append(m hw.Metrics) *series {
	values := h.values
	if len(values) >= maxSamples {
		values = values[len(values)-maxSamples+1:]
	}
	next := make([]hw.Metrics, len(values)+1)
	copy(next, values)
	next[len(values)] = m
	return &series{values: next}
}

type dashboard struct {
	app             *panel
	history         *ui.Signal[*series]
	sensors         *ui.Signal[[]string]
	window          *mygo.Window
	icon            *mygo.Tray
	cancel          context.CancelFunc
	visible         bool
	source          hw.Scenario
	seconds, layout int
}

func newDashboard(a *panel) *dashboard {
	return &dashboard{app: a, history: ui.NewSignal(&series{}), sensors: ui.NewSignalFunc([]string{}, slices.Equal[[]string])}
}

// Only rebuild the sensor picker if the list changes. Normal samples
// must not dismiss an open dropdown in Settings.
func (d *dashboard) setHistory(h *series) {
	d.history.Set(h)
	var names []string
	for name := range h.last().Temperatures {
		names = append(names, name)
	}
	slices.Sort(names)
	d.sensors.Set(names)
}
func (d *dashboard) sample(m hw.Metrics) hw.Metrics {
	if d.source != hw.Live && m.BatteryWatts != nil {
		if r := d.app.report.Peek(); r != nil && r.Online != nil && !*r.Online {
			v := -math.Abs(*m.BatteryWatts)
			m.BatteryWatts = &v
		}
	}
	return m
}
func (d *dashboard) stop() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	if d.icon != nil {
		d.icon.Destroy()
		d.icon = nil
	}
}
func (d *dashboard) remember() {
	if !d.visible || d.window == nil || d.window.IsMinimized() {
		return
	}
	x, y := d.window.Position()
	d.app.configure(func(c *settings) { c.Meters.X = x; c.Meters.Y = y; c.Meters.Placed = true })
}
func dimensions(mode int) (int, int) {
	switch mode {
	case 1:
		return 548, 120
	case 2:
		return 324, 172
	}
	return 568, 440
}
func (d *dashboard) position() {
	prefs := d.app.cfg.Peek().Meters
	w, h := dimensions(prefs.Layout)
	d.window.SetContentSize(w, h)
	d.layout = prefs.Layout
	if !prefs.Placed {
		d.window.Center()
		return
	}
	box := d.window.Bounds()
	box.X = prefs.X
	box.Y = prefs.Y
	wa := mygo.Screen.DisplayMatching(box).WorkArea
	d.window.SetPosition(bound(box.X, wa.X, max(wa.X, wa.X+wa.Width-box.Width)), bound(box.Y, wa.Y, max(wa.Y, wa.Y+wa.Height-box.Height)))
}

func (d *dashboard) open() {
	if d.window == nil {
		w, h := dimensions(d.app.cfg.Peek().Meters.Layout)
		d.window = mygo.NewWindow(mygo.WindowOptions{Title: title + d.app.lang.Peek().tr(" · 监视器"), Width: w, Height: h, UseContentSize: true, Hidden: true, DisableMaximize: true, DisableResize: true, Content: ui.View(d.view)})
		d.window.SetIcon(trayIcon())
		d.window.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			e.PreventDefault()
			d.remember()
			d.visible = false
			d.window.Hide()
			d.sync()
		})
	}
	if !d.visible {
		d.position()
	}
	if d.window.IsMinimized() {
		d.window.Restore()
	}
	d.visible = true
	d.window.Show()
	d.window.Focus()
	d.sync()
}

func (d *dashboard) sync() {
	a := d.app
	if !a.running || a.sleeping {
		d.stop()
		return
	}
	if d.window != nil {
		d.window.SetTitle(title + a.lang.Peek().tr(" · 监视器"))
	}
	prefs := a.cfg.Peek().Meters
	src := a.source.Peek()
	if d.visible && d.window != nil {
		if d.source != src {
			d.position()
		} else if d.layout != prefs.Layout {
			w, h := dimensions(prefs.Layout)
			d.window.SetContentSize(w, h)
			d.layout = prefs.Layout
		}
	}
	if !prefs.Tray && d.icon != nil {
		d.icon.Destroy()
		d.icon = nil
	}
	if prefs.Tray && d.icon == nil {
		icon, err := mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), ToolTip: a.lang.Peek().tr("Xi Control · 监视器")})
		if err != nil {
			a.message.Set("创建指标托盘失败")
		} else {
			d.icon = icon
			icon.OnClick(d.open)
			icon.OnRightClick(func() {
				icon.SetMenu(d.menu())
				defer icon.SetMenu(nil)
				icon.PopUpMenu()
			})
			icon.OnAppearanceChange(d.updateTray)
		}
	}
	if !d.visible && d.icon == nil {
		d.stop()
		if d.source != src {
			d.setHistory(&series{})
			d.source = src
		}
		return
	}
	if d.cancel != nil && d.source == src && d.seconds == prefs.Seconds {
		d.updateTray()
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	d.source, d.seconds = src, prefs.Seconds
	h := &series{}
	// The demo supplies a complete simulated history. Live history starts empty.
	if src != hw.Live {
		now := time.Now()
		for i := 0; i < maxSamples; i++ {
			m := hw.DemoMetrics(src, i)
			m.At = now.Add(-time.Duration((maxSamples-1-i)*prefs.Seconds) * time.Second)
			h.values = append(h.values, d.sample(m))
		}
	}
	d.setHistory(h)
	d.updateTray()
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	go monitorStream(ctx, src, prefs.Seconds, func(m hw.Metrics) {
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			d.setHistory(d.history.Peek().append(d.sample(m)))
			d.updateTray()
		})
	})
}

func monitorStream(ctx context.Context, src hw.Scenario, seconds int, emit func(hw.Metrics)) {
	delay := time.Duration(seconds) * time.Second
	if src != hw.Live {
		ticker := time.NewTicker(delay)
		defer ticker.Stop()
		for i := maxSamples; ; i++ {
			select {
			case <-ctx.Done():
				return
			case at := <-ticker.C:
				m := hw.DemoMetrics(src, i)
				m.At = at
				emit(m)
			}
		}
	}
	for ctx.Err() == nil {
		hw.LiveMetrics(ctx, seconds, emit)
		if ctx.Err() != nil {
			return
		}
		emit(hw.Metrics{At: time.Now()})
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(10*time.Second, delay)):
		}
	}
}

func (d *dashboard) menu() *mygo.Menu {
	p := d.app.cfg.Peek().Meters
	var items []*mygo.MenuItem
	for _, name := range meterNames {
		label := name
		if name == p.Metric {
			label = "✓ " + label
		}
		items = append(items, d.app.item(label, func() { d.app.configure(func(c *settings) { c.Meters.Metric = name }) }))
	}
	return mygo.NewMenu(items)
}

func trayMeterImage(value *float64, color s.Color) []byte {
	label := "—"
	if value != nil {
		label = strconv.Itoa(int(math.Round(*value)))
	}
	size := float32(25)
	if len(label) > 3 {
		size = 13
	} else if len(label) == 3 {
		size = 17
	}
	img := ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent))
		ui.Box().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(size), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
		})
	}, 32, 32, 1)
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}
func (d *dashboard) updateTray() {
	if d.icon == nil {
		return
	}
	p := d.app.cfg.Peek().Meters
	m := d.history.Peek().last()
	value, _ := reading(m, p.Metric, p.Sensor)
	color := bright.text
	if d.icon.Dark() {
		color = dark.text
	}
	if p.Metric == "温度" && value != nil && *value >= 85 {
		color = s.Hex("#ef5247")
	}
	tip := d.source.Label() + " · " + p.Metric + " " + meterText(m, p.Metric, p.Sensor)
	if p.Metric == "温度" {
		tip += " · " + labelOr(p.Sensor, "热点")
	}
	d.icon.SetIcon(trayMeterImage(value, color), false)
	d.icon.SetToolTip(d.app.lang.Peek().tr(tip))
}
