package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type machine struct {
	simulation
	writes   []string
	reject   error
	fallback bool
	saved    settings
}

func (m *machine) Firmware(_ context.Context, f hw.Firmware, mode string, limit int) (hw.Firmware, error) {
	m.writes = append(m.writes, mode)
	if m.reject != nil {
		return f, m.reject
	}
	if mode != "" {
		f.Mode = mode
	} else {
		f.Limit = limit
	}
	return f, nil
}
func (m *machine) Toggle(_ context.Context, d hw.Device, enable, persistent bool) (hw.Device, error) {
	m.writes = append(m.writes, d.Instance)
	if !persistent && m.fallback {
		return d, errors.New("temporary unavailable")
	}
	if persistent && !enable && m.saved.touch(d.Kind).Owned.Instance != d.Instance {
		panic("no recovery record")
	}
	d.Problem = 22
	if enable {
		d.Problem = 0
	}
	return d, nil
}
func fixture(t *testing.T) (*control, *machine) {
	t.Helper()
	r := hw.NewReader(hw.Classic).Read(t.Context())
	r.Source = "live"
	r.Boot = "A"
	r.Devices[1].Instance = "screen"
	r.Devices[2].Instance = "pad"
	m := &machine{}
	c := &control{r: r, io: m, cfg: defaults(), save: func(v settings) error { m.saved = v; return nil }}
	if err := c.reconcile(t.Context(), true, true); err != nil || len(m.writes) > 0 {
		t.Fatal(err, m.writes)
	}
	return c, m
}
func TestLimitIntent(t *testing.T) {
	c, m := fixture(t)
	ctx := t.Context()
	m.reject = hw.ErrRejected
	if _, err := c.perform(ctx, "充满"); err == nil || m.saved.Target != 0 {
		t.Fatal(err, m.saved)
	}
	m.reject = nil
	if _, err := c.perform(ctx, "充满"); err != nil || m.saved.Target != 100 {
		t.Fatal(err, m.saved)
	}
	c.r.Firmware.Limit = 70
	for range 2 {
		if err := c.reconcile(ctx, false, true); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.writes) != 3 || c.r.Firmware.Limit != 100 {
		t.Fatal(m.writes, c.r)
	}
	c.r.Board = "different"
	c.r.Firmware.Limit = 80
	if err := c.reconcile(ctx, true, true); err != nil || len(m.writes) != 3 || m.saved.Target != 0 {
		t.Fatal(err, m.saved)
	}
}
func TestVisibility(t *testing.T) {
	c, m := fixture(t)
	r := &c.r
	for _, name := range hw.Modes[:4] {
		if !c.cfg.toggleMode(r, name, 0) {
			t.Fatal(name)
		}
	}
	if c.cfg.toggleMode(r, "全速", 0) || len(c.cfg.visible(r, 0)) != 2 || len(c.cfg.visible(r, 1)) != 6 {
		t.Fatal(c.cfg)
	}
	c.cfg.Hidden = [2]uint8{}
	m.reject = context.DeadlineExceeded
	c.perform(t.Context(), "均衡")
	if c.cfg.Rejected != [2]uint8{} {
		t.Fatal("learned timeout")
	}
	m.reject = hw.ErrRejected
	c.perform(t.Context(), "均衡")
	if !slices.Contains(c.cfg.visible(r, 1), "均衡") {
		t.Fatal("one supply")
	}
	*r.Online = false
	c.perform(t.Context(), "均衡")
	if slices.Contains(c.cfg.visible(r, 1), "均衡") {
		t.Fatal("both supplies")
	}
	r.BIOS = "new BIOS"
	c.cfg.identify(r)
	if !slices.Contains(c.cfg.visible(r, 1), "均衡") {
		t.Fatal("BIOS change")
	}
}
func TestDeviceIntent(t *testing.T) {
	ctx := t.Context()
	c, m := fixture(t)
	c.r.Devices[1].Problem = 22 // disabled by someone else
	m.fallback = true
	if _, err := c.perform(ctx, "touchpad"); err != nil || !m.saved.Pad.Owned.Persistent {
		t.Fatal(err, m.saved)
	}
	if err := c.reconcile(ctx, true, true); err != nil || len(m.writes) != 2 {
		t.Fatal("same boot", err, m.writes)
	}
	c.r.Boot = "B"
	if err := c.reconcile(ctx, true, true); err != nil || c.r.Devices[2].Problem != 0 || m.saved.Pad.Owned.Instance != "" || c.r.Devices[1].Problem != 22 {
		t.Fatal(err, m.saved, m.writes)
	}
	for _, id := range m.writes {
		if id != "pad" {
			t.Fatal("wrong device")
		}
	}
}
func TestKeepOffAndExternalChanges(t *testing.T) {
	ctx := t.Context()
	c, m := fixture(t)
	c.cfg.Screen.KeepOff = true
	if _, err := c.perform(ctx, "touchscreen"); err != nil {
		t.Fatal(err)
	}
	c.r.Boot = "B"
	c.r.Devices[1].Problem = 0
	if err := c.reconcile(ctx, true, true); err != nil || len(m.writes) != 2 || m.saved.Screen.Owned.Boot != "B" {
		t.Fatal(err, m.writes)
	}
	c.r.Devices[1].Problem = 0
	if err := c.reconcile(ctx, true, true); err != nil || len(m.writes) != 2 || m.saved.Screen.Owned.Instance != "" {
		t.Fatal("external enable", err)
	}
	c.r.Devices = append(c.r.Devices, c.r.Devices[1])
	if _, err := c.perform(ctx, "touchscreen"); err == nil || len(m.writes) != 2 {
		t.Fatal("ambiguous")
	}
}
func TestSettingsFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("HOME", dir)
	c := defaults()
	c.SyncPower = true
	c.Meters.Tray = true
	c.OSD.Hidden[1] = true
	c.KeyCodes[0x42] = "miDown"
	c.Meters.Sensor = "CPU Package"
	c.Bindings[miHold] = "监视器"
	c.Curves[0].train(120, 54)
	c.Rates[1] = 90
	for _, v := range []int{70, 60} {
		c.Threshold = v
		if err := saveSettings(c); err != nil {
			t.Fatal(err)
		}
		if got, err := loadSettings(); err != nil || got != c {
			t.Fatal(err, got)
		}
	}
	path, err := configPath()
	if err != nil || !strings.HasPrefix(path, dir) {
		t.Fatal(path, err)
	}
	if err := os.WriteFile(path, []byte(`{"Threshold":60,"Bindings":["循环性能","切换限充","快捷面板","切换限充","Copilot","投影"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSettings(); err != nil || got.Threshold != 60 || got.OSD != defaults().OSD || got.Curtain.MM != 12 || got.Meters != defaultMeters() || got.Bindings != defaultBindings() {
		t.Fatal("M2 migration", got, err)
	}
	if err := os.WriteFile(path, []byte(`{"Target": 25}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(); err == nil {
		t.Fatal("accepted invalid intent")
	}
}
func TestGestures(t *testing.T) {
	queue := make(chan func(), 10)
	var actions []int
	g := gesture{}
	defer g.reset()
	c := defaults()
	c.HoldMS, c.DoubleMS = 10, 10
	key := func(down bool) {
		g.input(down, c, func(fn func()) { queue <- fn }, func(s int) { actions = append(actions, s) })
	}
	wait := func() {
		select {
		case fn := <-queue:
			fn()
		case <-time.After(time.Second):
			t.Fatal("no gesture")
		}
	}
	key(true)
	key(false)
	wait()
	key(true)
	key(false)
	key(true)
	key(false)
	key(true)
	key(true)
	wait()
	key(false)
	key(true)
	key(false)
	g.reset()
	c.HoldMS, c.DoubleMS = 0, 0
	key(true)
	key(false)
	if !slices.Equal(actions, []int{miTap, miDouble, miHold, miTap}) {
		t.Fatal(actions)
	}
}
func TestSettingsView(t *testing.T) {
	p := demo(t, hw.Classic)
	tt := ui.NewTester(p.settingsView, settingsWidth, settingsHeight)
	for _, name := range []string{"电池", "保护60%", "功能", "触控板显示", "性能", "接电模式高性能", "常规", "浅色", "双击关闭", "预览提示"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	p.trigger(miTap)
	if p.report.Peek().Firmware.Mode != "全速" || p.report.Peek().Firmware.Limit != 60 || p.cfg.Peek().DoubleMS != 0 || !p.light.Peek() || p.live != defaults() {
		t.Fatal(p.cfg.Peek(), p.report.Peek())
	}
	panel := ui.NewTester(p.view, width, height)
	if panel.HasText("触控板") || !panel.HasText("60%") {
		t.Fatal(panel.Texts())
	}
	echo := demo(t, hw.Echo)
	if ui.NewTester(echo.view, width, height).HasText("触摸屏") {
		t.Fatal("missing screen")
	}
}

func TestExternalReenableDropsOwnership(t *testing.T) {
	c, m := fixture(t)
	m.fallback = true
	c.cfg.Pad.KeepOff = true
	ctx := t.Context()
	if _, err := c.perform(ctx, "touchpad"); err != nil {
		t.Fatal(err)
	}
	c.r.Devices[2].Problem = 0
	c.cfg.Target = 60
	if err := c.reconcile(ctx, false, false); err != nil || m.saved.Pad.Owned.Instance != "" || len(m.writes) != 2 {
		t.Fatal(err, m.saved, m.writes)
	}
	c.r.Boot = "B"
	c.r.Devices[2].Problem = 22
	if err := c.reconcile(ctx, true, false); err != nil || len(m.writes) != 2 {
		t.Fatal(err, m.writes)
	}
}
