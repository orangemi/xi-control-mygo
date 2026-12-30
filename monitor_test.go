package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func TestMeterReadings(t *testing.T) {
	zero, drain := 0.0, -12.5
	m := hw.Metrics{CPU: &zero, BatteryWatts: &drain, Temperatures: map[string]float64{"CPU": 85, "GPU": 53, "invalid": 250}}
	if meterText(m, "NPU", "") != "—" || meterText(m, "CPU", "") != "0.0 %" || meterText(m, "电池", "") != "-12.5 W" || metricDetail(m, "电池", "") != "放电" {
		t.Fatal(m)
	}
	if meterText(m, "温度", "") != "85.0 °C" || meterText(m, "温度", "GPU") != "53.0 °C" || meterText(m, "温度", "missing") != "—" || meterColor(dark, m, "温度", "") == meterColor(dark, m, "温度", "GPU") {
		t.Fatal(m)
	}
	h := &series{}
	for i := 0; i < maxSamples+5; i++ {
		h = h.append(hw.Metrics{At: time.Unix(int64(i), 0)})
	}
	if len(h.values) != maxSamples || h.values[0].At.Unix() != 5 || h.last().At.Unix() != maxSamples+4 {
		t.Fatal(h)
	}
}

func TestMonitorLifecycle(t *testing.T) {
	a := demo(t, hw.Classic)
	a.post = func(func()) {}
	a.running = true
	d := a.monitor
	defer d.stop()
	d.sync()
	if d.cancel != nil {
		t.Fatal("started without a consumer")
	}
	d.visible = true
	d.sync()
	h := d.history.Peek()
	if d.cancel == nil || len(h.values) != maxSamples || h.last().NPU == nil || len(d.sensors.Peek()) != 2 {
		t.Fatal("missing demo samples")
	}
	a.configure(func(c *settings) { c.Meters.Metric = "温度" })
	if d.history.Peek() != h {
		t.Fatal("changing metric discarded samples")
	}
	a.source.Set(hw.Absent)
	d.sync()
	if d.history.Peek().last().NPU != nil || len(d.sensors.Peek()) != 0 {
		t.Fatal("mixed sources")
	}
	a.sleeping = true
	d.sync()
	if d.cancel != nil {
		t.Fatal("running during suspend")
	}
	a.sleeping = false
	d.sync()
	if d.cancel == nil {
		t.Fatal("did not resume")
	}
	d.visible = false
	a.source.Set(hw.Live)
	d.sync()
	if d.cancel != nil || len(d.history.Peek().values) != 0 {
		t.Fatal("retained demo data in live mode")
	}
}

func TestMonitorAndKeySettings(t *testing.T) {
	a := demo(t, hw.Classic)
	tt := ui.NewTester(a.settingsView, settingsWidth, settingsHeight)
	click := func(names ...string) {
		t.Helper()
		for _, name := range names {
			if err := tt.Click(name); err != nil {
				t.Fatal(name, err, tt.Texts())
			}
		}
	}
	click("监控", "指标温度", "间隔5 秒", "第二托盘图标", "视图大字")
	m := hw.DemoMetrics(hw.Classic, 1)
	a.monitor.setHistory((&series{}).append(m))
	tt.Frame()
	click("选择温度来源", "GPU Core")
	p := a.cfg.Peek().Meters
	if p.Metric != "温度" || p.Sensor != "GPU Core" || p.Seconds != 5 || !p.Tray || p.Layout != 2 {
		t.Fatal(p)
	}
	click("按键", "选择Mi 单击", "切换限充", "模拟Mi 单击")
	if a.cfg.Peek().Bindings[miTap] != "切换限充" || a.report.Peek().Firmware.Limit != 100 {
		t.Fatal(a.cfg.Peek().Bindings, a.report.Peek().Firmware)
	}
	click("模拟AI 键")
	if a.message.Peek() != "模拟 · Copilot" {
		t.Fatal(a.message.Peek())
	}
	click("重置按键")
	if a.cfg.Peek().Bindings != defaultBindings() || a.live != defaults() {
		t.Fatal(a.cfg.Peek())
	}
	for i := range layoutNames {
		a.configure(func(c *settings) { c.Meters.Layout = i })
		w, h := dimensions(i)
		view := ui.NewTester(a.monitor.view, float32(w), float32(h))
		if !view.HasText(meterText(m, "温度", "GPU Core")) {
			t.Fatal(i, view.Texts())
		}
		view.ClickCount(ui.Point{X: 90, Y: float32(h) - 55}, 2)
		if a.cfg.Peek().Meters.Layout != (i+1)%len(layoutNames) {
			t.Fatal("double click", i)
		}
	}
}

func TestKeyOverrides(t *testing.T) {
	a := demo(t, hw.Classic)
	a.configure(func(c *settings) { c.MiDisabled = true; c.Bindings[settingsKey] = "无动作" })
	a.trigger(miDouble)
	a.trigger(settingsKey)
	if a.report.Peek().Firmware.Limit != 80 {
		t.Fatal("disabled key invoked")
	}
	a.panelVisible = func() bool { return true }
	a.trigger(settingsKey)
	if a.report.Peek().Firmware.Limit != 100 {
		t.Fatal("missing panel override")
	}
	for _, action := range actions[slices.Index(actions, "投影"):] {
		a.configure(func(c *settings) { c.Bindings[projectionKey] = action })
		a.trigger(projectionKey)
		if a.message.Peek() != "模拟 · "+action {
			t.Fatal(action, a.message.Peek())
		}
	}
	b := defaultBindings()
	b[0] = "other"
	if validBindings(b) {
		t.Fatal("unknown action")
	}
	for _, sec := range []int{0, 1, 10, 60, 61} {
		m := defaultMeters()
		m.Seconds = sec
		if m.valid() != (sec > 0 && sec <= 60) {
			t.Fatal(sec)
		}
	}
}
