package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func TestKeyMap(t *testing.T) {
	var codes keyCodes
	if codes.kind(0x18) != "miDown" || codes.kind(0x19) != "miUp" {
		t.Fatal("missing alternate Mi pair")
	}
	if err := json.Unmarshal([]byte(`{"miDown":"0x42","miUp":"67"}`), &codes); err != nil {
		t.Fatal(err)
	}
	if codes.kind(0x42) != "miDown" || codes.kind(0x43) != "miUp" || codes.kind(0x25) != "" || codes.kind(0x18) != "" || codes.kind(0x21) != "mic" {
		t.Fatal("overrides did not replace aliases")
	}
	b, err := json.Marshal(codes)
	var restored keyCodes
	if err != nil || json.Unmarshal(b, &restored) != nil || restored != codes {
		t.Fatal(string(b), err)
	}
	for _, bad := range []string{`{"miDown":"256"}`, `{"mic":"0x10","settings":"16"}`, `{"invalid":"5"}`, `{"mic":"1","MIC":"2"}`} {
		if json.Unmarshal([]byte(bad), &restored) == nil {
			t.Fatal(bad)
		}
	}
}

func TestFirmwareKeyStates(t *testing.T) {
	a := demo(t, hw.Classic)
	emit := func(code, value byte, want string) {
		t.Helper()
		a.message.Set("")
		a.hardwareKey(hw.KeyEvent{Code: code, Value: value})
		if got := a.message.Peek(); got != want {
			t.Fatalf("%02x %02x = %q, want %q", code, value, got, want)
		}
	}
	emit(1, 1, "投影 · 请检查外接显示器")
	emit(1, 0, "模拟 · 投影")
	emit(2, 0, "模拟 · 截图")
	emit(3, 0, "模拟 · 任务视图")
	emit(11, 0, "模拟 · 计算器")
	emit(0x21, 0, "麦克风 · 已静音")
	emit(0x21, 1, "麦克风 · 已开启")
	emit(0x21, 2, "")
	a.hardwareKey(hw.KeyEvent{Code: 0x21, MissingValue: true})
	if a.message.Peek() != "" {
		t.Fatal("inferred microphone state")
	}
	emit(5, 0, "键盘背光 · 关闭")
	emit(5, 5, "键盘背光 · 50%")
	emit(5, 10, "键盘背光 · 100%")
	emit(5, 128, "键盘背光 · 自动")
	emit(6, 0, "触控板 · 关闭")
	emit(0x24, 0, "")
	emit(0xef, 0xfb, "")
	if !strings.Contains(a.lastKey.Peek(), "0xEF") {
		t.Fatal(a.lastKey.Peek())
	}
	for i, code := range []byte{9, 13, 7, 23} {
		emit(code, 1, lockNames[i]+" · 开启")
		a.configure(func(c *settings) { c.OSD.Hidden[i] = true })
		emit(code, 0, "")
	}
	for i := 0; i < 40; i++ {
		emit(0xff, byte(i), "")
	}
	if len(a.keyLog) != 32 || !strings.Contains(a.keyLog[0], "0x08") {
		t.Fatal(a.keyLog)
	}
	a.configure(func(c *settings) { c.Pad.Hidden = true })
	emit(16, 0, "")
	a.locked = true
	emit(0x21, 1, "")
	if a.live != defaults() {
		t.Fatal("simulator leaked into live preferences")
	}
}

func TestConfirmedPerformance(t *testing.T) {
	c, m := fixture(t)
	f := c.r.Firmware
	old := c.cfg
	if msg, err := c.confirmMode(f); msg != "" || err != nil || c.cfg != old {
		t.Fatal("echo", msg, err)
	}
	f.Mode = "高性能"
	f.ModeState = hw.Denied
	if _, err := c.confirmMode(f); err == nil || c.cfg != old || c.r.Firmware.Mode == f.Mode {
		t.Fatal("accepted unconfirmed value")
	}
	f.ModeState = hw.OK
	if msg, err := c.confirmMode(f); err != nil || msg != "性能模式 · 高性能" || m.saved.LastMode != "高性能" || len(m.writes) != 0 {
		t.Fatal(msg, err)
	}
}

type padWriter struct {
	simulation
	calls  int
	refuse bool
}

func (w *padWriter) SetCurtain(_ context.Context, _ hw.Device, old, want hw.CurtainValue) (hw.CurtainValue, error) {
	w.calls++
	if w.refuse {
		return old, hw.ErrAccess
	}
	return want, nil
}
func TestTouchpadRestore(t *testing.T) {
	for _, before := range []hw.CurtainValue{{}, {Exists: true, Value: 0}, {Exists: true, Value: 345}} {
		c, m := fixture(t)
		w := &padWriter{}
		c.io = w
		c.r.Touchpad.Bottom = before
		for _, mm := range curtainSizes {
			if _, err := c.setCurtain(t.Context(), true, mm); err != nil || m.saved.Curtain.Original != before || c.r.Touchpad.Bottom.Value != uint32(mm*100) {
				t.Fatal(mm, err)
			}
		}
		if _, err := c.setCurtain(t.Context(), false, 20); err != nil || m.saved.Curtain.Active || c.r.Touchpad.Bottom != before {
			t.Fatal(before, err)
		}
	}
}
func TestTouchpadFailureAndOwnership(t *testing.T) {
	c, m := fixture(t)
	w := &padWriter{refuse: true}
	c.io = w
	if _, err := c.setCurtain(t.Context(), true, 12); !errors.Is(err, hw.ErrAccess) || m.saved.Curtain.Active {
		t.Fatal("failed write", err)
	}
	w.refuse = false
	if _, err := c.setCurtain(t.Context(), true, 12); err != nil {
		t.Fatal(err)
	}
	c.r.Touchpad.Bottom.Value = 300
	if _, err := c.setCurtain(t.Context(), true, 15); err == nil {
		t.Fatal("overwrote external settings")
	}
	if _, err := c.setCurtain(t.Context(), false, 12); err != nil || w.calls != 2 || m.saved.Curtain.Active || c.r.Touchpad.Bottom.Value != 300 {
		t.Fatal("external restore", err, w.calls)
	}
	c.save = func(settings) error { return errors.New("full") }
	if _, err := c.setCurtain(t.Context(), true, 10); err == nil || w.calls != 2 || c.cfg.Curtain.Active {
		t.Fatal("wrote before saving recovery")
	}
	c.r.Devices = append(c.r.Devices, c.r.Devices[2])
	if _, err := c.setCurtain(t.Context(), true, 12); !errors.Is(err, hw.ErrChanged) {
		t.Fatal(err)
	}
}

func TestInputPages(t *testing.T) {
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
	click("触控板", "区域15 mm", "底部防误触")
	if !a.cfg.Peek().Curtain.Active || a.report.Peek().Touchpad.Bottom.Value != 1500 {
		t.Fatal(a.cfg.Peek().Curtain)
	}
	click("底部防误触", "提示", "位置右上", "不透明度65%", "时长4 秒", "淡出", "提示Caps Lock", "模拟背光")
	cfg := a.cfg.Peek()
	if cfg.OSD.Position != 2 || cfg.OSD.Opacity != 65 || cfg.OSDMS != 4000 || cfg.OSD.Fade || !cfg.OSD.Hidden[0] || a.message.Peek() != "键盘背光 · 50%" {
		t.Fatal(cfg.OSD, a.message.Peek())
	}
	click("按键", "选择Copilot 键")
	tt.Key(0, ui.KeyHome)
	for i := 0; actions[i] != "自定义启动"; i++ {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	click("编辑Copilot 键", "启动目标")
	tt.Type(`%USERPROFILE%\My Documents\example app.exe`)
	// Background snapshots should not replace the editor or its draft.
	report := *a.report.Peek()
	a.report.Set(&report)
	a.message.Set("正在刷新")
	tt.Frame()
	click("启动参数输入")
	tt.Type(`--name "two words"`)
	click("保存启动目标", "模拟Copilot 键")
	if a.cfg.Peek().Launch[copilotKey].Path != `%USERPROFILE%\My Documents\example app.exe` || a.cfg.Peek().Launch[copilotKey].Arguments != `--name "two words"` || a.message.Peek() != "模拟 · 自定义启动" || a.live != defaults() {
		t.Fatal(a.cfg.Peek().Launch, a.message.Peek())
	}
}

func TestOverlayBounds(t *testing.T) {
	for i, want := range []int{-1896, -1152, -408} {
		if got := osdAxis(-1920, 1920, 384, i, 24); got != want {
			t.Fatal(i, got)
		}
		if got := osdAxis(0, 60, 60, i, 56); got != 0 {
			t.Fatal(got)
		}
	}
	if osdIcon("模拟 · 性能模式 · 全速") != "全速" || osdIcon("麦克风同步失败") != "错误" {
		t.Fatal("wrong icon")
	}
}
