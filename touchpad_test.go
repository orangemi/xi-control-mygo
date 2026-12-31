package main

import (
	"context"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func TestTouchpadPreview(t *testing.T) {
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
	var osd string
	a.notify = func(s string) { osd = s }
	click("触控板", "触控板滑动", "边缘滑动", "宽度15 mm", "灵敏度慢", "间隔100 ms", "滑动强度中")
	drag := func() {
		t.Helper()
		area, ok := tt.Find("滑动预览")
		if !ok {
			t.Fatal("missing touchpad")
		}
		p := ui.Point{X: area.X + 12, Y: area.Y + 100}
		tt.PressButton(p, 0, 1)
		for range 3 {
			p.Y -= 28
			tt.MoveTo(p)
			tt.Frame()
		}
		tt.ReleaseButton(p, 0)
	}
	drag()
	if got := a.pad.levels.Peek(); got != [2]int{87, 40} || osd != "模拟 · 亮度 · 87%" {
		t.Fatal(got, osd)
	}
	click("交换左右", "级别提示")
	osd = ""
	drag()
	if got := a.pad.levels.Peek(); got != [2]int{87, 62} || osd != "" {
		t.Fatal(got, osd)
	}
	click("触控板按压", "点击振感强", "按压力度重 · 140")
	selectAction := func(index int) {
		click("选择重按动作")
		tt.Key(0, ui.KeyHome)
		for range index {
			tt.Key(0, ui.KeyDown)
		}
		tt.Key(0, ui.KeyEnter)
	}
	selectAction(0)
	want := hw.Force{Vibration: 104, Pressure: 140, Slide: 60, Heavy: 1}
	g := a.cfg.Peek().Gestures
	if g.Heavy != "右击" || g.Swipes != 3 || g.StripMM != 15 || g.PulseMS != 100 || a.state.Force != want {
		t.Fatal(g, a.state.Force)
	}
	for _, kind := range []string{"轻按", "拖动", "重按"} {
		click("模拟" + kind)
		if (kind == "重按") != (a.message.Peek() == "模拟 · 右击") {
			t.Fatal(kind, a.message.Peek())
		}
	}
	selectAction(3 + slices.Index(actions, "自定义启动"))
	click("编辑重按", "启动目标")
	tt.Type("https://example.com")
	click("保存启动目标", "模拟重按")
	if a.cfg.Peek().Gestures.Launch.Path != "https://example.com" || a.message.Peek() != "模拟 · 自定义启动" {
		t.Fatal(a.cfg.Peek().Gestures, a.message.Peek())
	}
	selectAction(3)
	if a.state.Force.Heavy != 2 || a.live != defaults() || a.pad.cancel != nil {
		t.Fatal("simulation leaked into live state")
	}
}

func TestPadCapabilities(t *testing.T) {
	a := demo(t, hw.Echo)
	tt := ui.NewTester(a.settingsView, settingsWidth, settingsHeight)
	if err := tt.Click("触控板"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("触控板按压"); ok {
		t.Fatal("no force channel")
	}
	if err := tt.Click("触控板滑动"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("每档振动"); ok {
		t.Fatal("no pulses")
	}
	opt := defaultPadSettings()
	if !opt.valid() || opt.Edges || opt.Heavy != "无动作" {
		t.Fatal(opt)
	}
	opt.Edges = true
	opt.Heavy = "双击"
	for _, caps := range []hw.PadInfo{{}, {Raw: true}, {Raw: true, Pressure: true}} {
		v := opt.effective(caps)
		if v.Heavy != "" || v.Pulses || v.Edges != caps.Raw {
			t.Fatal(v)
		}
	}
	opt.PulseMS = 0
	if opt.valid() {
		t.Fatal("invalid frequency")
	}
	// An existing live receiver must be released when switching to a preview.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a.pad.cancel = cancel
	a.syncPad()
	if ctx.Err() == nil || a.pad.cancel != nil {
		t.Fatal("receiver still active")
	}
}
