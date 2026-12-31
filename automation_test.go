package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type recorder struct {
	simulation
	modes               []string
	overlays            []string
	lids, rates, levels []int
}

func (r *recorder) Firmware(ctx context.Context, f hw.Firmware, m string, n int) (hw.Firmware, error) {
	r.modes = append(r.modes, m)
	if m == "全速" {
		return f, hw.ErrRejected
	}
	return r.simulation.Firmware(ctx, f, m, n)
}
func (r *recorder) SetLid(_ string, _, goal int) error { r.lids = append(r.lids, goal); return nil }
func (r *recorder) SetOverlay(_ bool, _ hw.Policy, goal string) error {
	r.overlays = append(r.overlays, goal)
	return nil
}
func (r *recorder) SetRate(_ hw.Display, goal int) error { r.rates = append(r.rates, goal); return nil }
func (r *recorder) SetBrightness(_ context.Context, _, goal int) error {
	r.levels = append(r.levels, goal)
	return nil
}
func automationFixture(t *testing.T) (*control, *recorder) {
	t.Helper()
	c := demo(t, hw.Classic).temporary()
	io := &recorder{}
	c.io = io
	c.sys = io
	return c, io
}

func TestPowerPolicy(t *testing.T) {
	ctx := t.Context()
	c, r := automationFixture(t)
	if err := c.performance(ctx); err != nil || len(r.modes) > 0 {
		t.Fatal(err)
	}
	if _, err := c.perform(ctx, "静音"); err != nil {
		t.Fatal(err)
	}
	c.cfg.Startup = "恢复上次"
	c.r.Firmware.Mode = "智能"
	if err := c.performance(ctx); err != nil || c.r.Firmware.Mode != "静音" {
		t.Fatal(err, c.r.Firmware)
	}
	c.cfg.Startup = "按供电"
	c.cfg.Profiles = [2]string{"", "全速"}
	if err := c.performance(ctx); err == nil || c.r.Firmware.Mode != "智能" || c.cfg.LastMode != "静音" || c.cfg.Rejected != [2]uint8{} {
		t.Fatal("automatic fallback", err, c.cfg)
	}
	*c.r.Online = false
	if err := c.performance(ctx); err != nil || len(r.modes) != 4 {
		t.Fatal(err, r.modes)
	}
	c.cfg.Startup = "固定当前"
	c.cfg.FixedMode = "节能"
	if err := c.performance(ctx); err != nil || c.r.Firmware.Mode != "节能" {
		t.Fatal(err)
	}
}
func TestPowerOwnership(t *testing.T) {
	c, r := automationFixture(t)
	c.cfg.SyncPower = true
	c.r.Firmware.Mode = "高性能"
	c.r.Policy.Service = "running"
	if c.syncOverlay() == nil || len(r.overlays) > 0 {
		t.Fatal("service conflict")
	}
	c.r.Policy.Service = "stopped"
	if err := c.syncOverlay(); err != nil {
		t.Fatal(err)
	}
	c.cfg.SyncPower = false
	if err := c.syncOverlay(); err != nil || !slices.Equal(r.overlays, []string{"最佳性能", "平衡"}) {
		t.Fatal(err, r.overlays)
	}
	c.cfg.SyncPower = true
	c.syncOverlay()
	c.r.Policy.Overlay = "最佳能效"
	c.cfg.SyncPower = false
	if err := c.syncOverlay(); err != nil || len(r.overlays) != 3 || c.cfg.Changes[1].Written != "" {
		t.Fatal(err, r.overlays)
	}
	if err := c.wake(true); err != nil {
		t.Fatal(err)
	}
	c.state = session{} // restart after abnormal exit
	if err := c.reconcile(t.Context(), true, false); err != nil || !slices.Equal(r.lids, []int{0, 1}) {
		t.Fatal(err, r.lids)
	}
	if err := c.wake(true); err != nil {
		t.Fatal(err)
	}
	*c.r.Policy.LidAC = 2
	if err := c.wake(false); err != nil || len(r.lids) != 3 {
		t.Fatal("user override", err, r.lids)
	}
	c.save = func(settings) error { return errors.New("read only") }
	if c.wake(true) == nil || len(r.lids) != 3 {
		t.Fatal("no rollback record")
	}
}

func TestTravelRecovery(t *testing.T) {
	ctx := t.Context()
	c, _ := automationFixture(t)
	c.cfg.Threshold = 60
	c.cfg.TravelGoal = 80
	if c.travel(ctx, true) == nil {
		t.Fatal("unprotected")
	}
	if _, err := c.perform(ctx, "保护"); err != nil {
		t.Fatal(err)
	}
	if err := c.travel(ctx, true); err != nil || c.cfg.Target != 60 || c.r.Firmware.Limit != 80 {
		t.Fatal(err)
	}
	if err := c.restoreLimit(ctx); err != nil || !c.cfg.Traveling {
		t.Fatal(err)
	}
	for _, pct := range []int{78, 79, 80} {
		*c.r.Percent = pct
		c.state.Alert = ""
		if err := c.alerts(time.Now()); err != nil || (c.state.Alert != "") != (pct == 79) {
			t.Fatal(pct, err, c.state)
		}
	}
	*c.r.Online = false
	if err := c.restoreLimit(ctx); err != nil || c.cfg.Traveling || c.r.Firmware.Limit != 60 {
		t.Fatal(err)
	}
	*c.r.Online = true
	c.cfg.TravelGoal = 100
	if err := c.travel(ctx, true); err != nil {
		t.Fatal(err)
	}
	*c.r.Percent = 99
	c.alerts(time.Now())
	if c.state.Alert != "" {
		t.Fatal(c.state)
	}
	*c.r.Percent = 100
	c.alerts(time.Now())
	if c.state.Alert == "" {
		t.Fatal(c.state)
	}
	if _, err := c.perform(ctx, "保护"); err != nil || c.cfg.Traveling || c.r.Firmware.Limit != 60 {
		t.Fatal(err)
	}
}
func TestSoftAlerts(t *testing.T) {
	c, _ := automationFixture(t)
	c.cfg.SoftAlert = true
	*c.r.Percent = 81
	now := time.Now()
	c.alerts(now)
	if c.state.Alert != "" {
		t.Fatal("hardware supported")
	}
	c.r.Firmware.LimitState = hw.Rejected
	for i := 0; i <= 60; i++ {
		c.state.Alert = ""
		c.alerts(now.Add(time.Duration(i) * time.Minute))
		if strings.Contains(c.state.Alert, "不会停止充电") != (i%15 == 0 && i < 60) {
			t.Fatal(i, c.state)
		}
	}
	*c.r.Online = false
	c.alerts(now)
	if c.state.Reminders != 0 {
		t.Fatal(c.state)
	}
	if charger(hw.Firmware{}, 60) == charger(hw.Firmware{AdapterKnown: true}, 60) || !strings.Contains(charger(hw.Firmware{AdapterKnown: true, AdapterWatts: 45}, 60), "弱充") {
		t.Fatal("adapter reporting")
	}
}
func TestBrightnessCap(t *testing.T) {
	c, r := automationFixture(t)
	c.cfg.Cap = true
	c.cfg.Remember = true
	now := time.Now()
	run := func(d time.Duration, event bool) {
		if err := c.light(t.Context(), now.Add(d), event); err != nil {
			t.Fatal(err)
		}
	}
	run(0, true)
	if c.cfg.Memory[1] != 65 {
		t.Fatal(c.cfg.Memory)
	}
	c.state.Light = lightState{}
	*c.r.Bright = 100
	run(0, false)
	run(time.Minute, false)
	if !slices.Equal(r.levels, []int{90}) || c.cfg.Memory[1] != 65 {
		t.Fatal(r.levels, c.cfg.Memory)
	}
	*c.r.Bright = 98
	run(2*time.Minute, false)
	run(time.Hour, false)
	if len(r.levels) != 1 {
		t.Fatal("backoff")
	}
	run(3*time.Hour, false)
	if *c.r.Bright != 89 {
		t.Fatal(*c.r.Bright)
	}
	*c.r.Policy.Adaptive = true
	run(4*time.Hour, false)
	if len(r.levels) != 2 {
		t.Fatal("adaptive conflict")
	}
	*c.r.Policy.Adaptive = false
	run(5*time.Hour, true)
	if *c.r.Bright != 65 {
		t.Fatal("restore")
	}
}
func TestLearning(t *testing.T) {
	c, _ := automationFixture(t)
	c.cfg.AutoLight = true
	now := time.Now()
	c.light(t.Context(), now, true)
	*c.r.Bright = 76
	c.light(t.Context(), now.Add(time.Second), false)
	if c.cfg.Curves[0] != standardCurve() || c.cfg.Curves[1].at(240) != 76 || !c.cfg.Curves[1].valid() {
		t.Fatal(c.cfg.Curves)
	}
	c.cfg.Learn = false
	c.cfg.Return = "始终"
	*c.r.Bright = 24
	c.light(t.Context(), now.Add(2*time.Second), false)
	if *c.r.Bright != 24 {
		t.Fatal("override")
	}
	c.light(t.Context(), now.Add(2*time.Minute), false)
	if *c.r.Bright != 76 {
		t.Fatal("return")
	}
	var s lightState
	s.median(now, 30, 10)
	s.median(now, 5000, 10)
	if s.median(now, 31, 10) != 31 || s.median(now, 44, 0) != 44 {
		t.Fatal("median")
	}
}
func TestRateCycle(t *testing.T) {
	c, r := automationFixture(t)
	c.cfg.AutoRate = true
	c.cfg.HoldRate = true
	c.cfg.Rates[1] = 105
	c.rate(false)
	if len(r.rates) != 0 {
		t.Fatal("equal distance should prefer 120")
	}
	c.cfg.Cycle = [16]int{90, 120}
	if err := c.rate(true); err != nil || c.cfg.Rates[1] != 90 {
		t.Fatal(err, c.cfg.Rates)
	}
	c.rate(false)
	if !slices.Equal(r.rates, []int{90}) {
		t.Fatal(r.rates)
	}
	c.cfg.Cycle = [16]int{90}
	if len(c.cfg.cycleRates(c.r.Display.Rates)) != 3 {
		t.Fatal("subset")
	}
	c.r.Display.Name = ""
	if c.rate(true) == nil {
		t.Fatal("external display")
	}
}
func TestAutomationUI(t *testing.T) {
	p := demo(t, hw.Classic)
	tt := ui.NewTester(p.settingsView, settingsWidth, settingsHeight)
	for _, name := range []string{"电池", "保护60%", "出行80%", "开始出行", "增加电量", "增加电量"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	if !p.cfg.Peek().Traveling || !p.cfg.Peek().TravelNotified {
		t.Fatal(tt.Texts(), p.cfg.Peek())
	}
	for _, name := range []string{"插拔电源", "屏幕", "自动刷新率", "曲线"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if p.report.Peek().Firmware.Limit != 60 || p.report.Peek().Display.Hz != 60 {
		t.Fatal(p.report.Peek())
	}
	if err := tt.Focus("亮度曲线"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyUp)
	if p.cfg.Peek().Curves[1].Points[1].Level != 25 {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyInsert)
	if p.cfg.Peek().Curves[1].N != 7 {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyDelete)
	if p.cfg.Peek().Curves[1].N != 6 || p.live != defaults() {
		t.Fatal("isolation")
	}
}

func TestCurvePointer(t *testing.T) {
	p := demo(t, hw.Classic)
	p.page.Set("曲线")
	tt := ui.NewTester(p.settingsView, settingsWidth, settingsHeight)
	box, ok := tt.Find("亮度曲线")
	if !ok {
		t.Fatal("graph")
	}
	at := ui.Point{X: box.X + 263, Y: box.Y + 120}
	tt.PressButton(at, 0, 2)
	tt.ReleaseButton(at, 0)
	if p.cfg.Peek().Curves[1].N != 7 {
		t.Fatal("double-click")
	}
	to := at
	to.Y -= 10
	tt.Drag(at, to)
	q := p.cfg.Peek().Curves[1]
	if !q.valid() || q.Points[3].Level < 56 {
		t.Fatal(q)
	}
	tt.PressButton(to, 1, 1)
	tt.ReleaseButton(to, 1)
	if p.cfg.Peek().Curves[1].N != 6 {
		t.Fatal("delete")
	}
}

func TestCurveBounds(t *testing.T) {
	q := standardCurve()
	for i := 0; i < 100; i++ {
		q.insert(point{i * 7, 100 - i})
		q.move(1, point{100000, 101})
		if !q.valid() {
			t.Fatal(q)
		}
	}
	if q.N != 12 {
		t.Fatal(q)
	}
	for range 20 {
		q.remove(0)
	}
	if q.N != 2 || !q.valid() {
		t.Fatal(q)
	}
}

func TestConfirmedProfileSurvivesSaveError(t *testing.T) {
	c, r := automationFixture(t)
	c.cfg.Startup = "固定当前"
	c.cfg.FixedMode = "静音"
	c.save = func(settings) error { return errors.New("disk full") }
	if err := c.performance(t.Context()); err == nil || c.r.Firmware.Mode != "静音" || !slices.Equal(r.modes, []string{"静音"}) {
		t.Fatalf("saving preferences must not cause a second firmware write: %v, %v", err, r.modes)
	}
}

type changedLid struct {
	simulation
	current *int
	applied bool
	writes  []int
}

func (s *changedLid) SetLid(_ string, _, want int) error {
	s.writes = append(s.writes, want)
	if want == 0 {
		// Another app chose "do nothing" before our compare-and-set.
		*s.current = 0
		if s.applied {
			return hw.ErrLidApplied
		}
		return hw.ErrChanged
	}
	return nil
}
func TestStaleLidSnapshotDoesNotClaimUserChange(t *testing.T) {
	c, _ := automationFixture(t)
	sys := &changedLid{current: c.r.Policy.LidAC}
	c.sys = sys
	if err := c.wake(true); !errors.Is(err, hw.ErrChanged) || len(sys.writes) != 1 || c.cfg.Lid.Plan != "" || c.state.Awake {
		t.Fatalf("stale lid snapshot: %v, writes %v, record %+v", err, sys.writes, c.cfg.Lid)
	}
}

func TestFailedLidActivationStillRestoresOwnWrite(t *testing.T) {
	c, _ := automationFixture(t)
	sys := &changedLid{current: c.r.Policy.LidAC, applied: true}
	c.sys = sys
	if err := c.wake(true); !errors.Is(err, hw.ErrLidApplied) || !slices.Equal(sys.writes, []int{0, 1}) || c.cfg.Lid.Plan != "" || c.state.Awake {
		t.Fatalf("failed activation: %v, writes %v, record %+v", err, sys.writes, c.cfg.Lid)
	}
}
