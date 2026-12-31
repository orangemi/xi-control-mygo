package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type overlayChange struct{ Original, Written string }
type lidChange struct {
	Plan     string
	Original int
}

type automation struct {
	Startup, LastMode, FixedMode string
	Profiles                     [2]string
	SyncPower                    bool
	Changes                      [2]overlayChange
	Lid                          lidChange
	AllowDark, HideAwake         bool

	TravelGoal                           int
	Traveling, TravelNotified            bool
	TravelSound, LockSound, LockToast    bool
	SoundFile                            string
	ChargeRejected, SoftAlert, SoftSound bool
	SoftLimit, RepeatMin, RepeatMax      int
	ShowWatts                            bool
	WeakWatts                            int

	Remember, Cap, AutoLight, Learn bool
	Memory, Caps                    [2]int
	Curves                          [2]curve
	MedianSec                       int
	Return                          string
	AutoRate, HoldRate, HideRate    bool
	Rates                           [2]int
	Cycle                           [16]int
}

func newAutomation() automation {
	return automation{Startup: "不更改", TravelGoal: 100, TravelSound: true, LockSound: true, LockToast: true, SoftLimit: 80, SoftSound: true, RepeatMin: 15, RepeatMax: 3, ShowWatts: true, WeakWatts: 60, Memory: [2]int{-1, -1}, Caps: [2]int{60, 80}, Curves: [2]curve{standardCurve(), standardCurve()}, MedianSec: 10, Learn: true, Return: "仅电池", Rates: [2]int{60, 120}}
}
func (c automation) valid() bool {
	for i := range 2 {
		if !c.Curves[i].valid() || c.Caps[i] < 1 || c.Caps[i] > 100 || c.Memory[i] < -1 || c.Memory[i] > 100 || c.Rates[i] < 2 || c.Rates[i] > 1000 {
			return false
		}
	}
	return c.MedianSec >= 0 && c.MedianSec <= 60 && c.SoftLimit >= 50 && c.SoftLimit <= 95 && c.SoftLimit%5 == 0 && c.RepeatMin > 0 && c.RepeatMin <= 1440 && c.RepeatMax >= 0 && c.RepeatMax <= 100 && (c.TravelGoal == 100 || slices.Contains(hw.Thresholds, c.TravelGoal))
}

type session struct {
	Force       hw.Force
	ForceDevice string
	Awake       bool
	Light       lightState
	Reminders   int
	Next        time.Time
	Alert       string
}

func (c *control) performance(ctx context.Context) error {
	cfg := &c.cfg
	mode := ""
	switch cfg.Startup {
	case "恢复上次":
		mode = cfg.LastMode
	case "固定当前":
		mode = cfg.FixedMode
	case "按供电":
		if c.r.Online != nil {
			mode = cfg.Profiles[supply(&c.r)]
		}
	}
	if mode == "" || mode == c.r.Firmware.Mode {
		return nil
	}
	err := c.firmware(ctx, mode, 0, false)
	if err == nil || mode == "智能" || errors.Is(err, hw.ErrChanged) || ctx.Err() != nil {
		return err
	}
	// A successful write can still return an error from persist. Do not
	// replace a mode already confirmed by the firmware.
	if c.r.Firmware.ModeState != hw.OK || c.r.Firmware.Mode == mode {
		return err
	}
	if c.r.Firmware.Mode != "智能" {
		if retry := c.firmware(ctx, "智能", 0, false); retry != nil {
			return errors.Join(err, retry)
		}
	}
	return fmt.Errorf("%s未生效，当前为智能", mode)
}

func overlayFor(mode string) string {
	switch mode {
	case "节能", "静音":
		return "最佳能效"
	case "智能", "均衡":
		return "平衡"
	case "高性能", "全速":
		return "最佳性能"
	}
	return ""
}
func conflict(p hw.Policy) string {
	switch {
	case p.Service == "running":
		return "MiDeviceService 正在运行"
	case p.Service == "unknown":
		return "无法确认 MiDeviceService 状态"
	case p.Scheme != hw.BalancedPlan:
		return "需要 Windows 平衡电源计划"
	case p.Overlay == "":
		return "无法读取 Windows 电源模式"
	}
	return ""
}

// Each source has an independent overlay. Only undo a value we can still
// identify, including when the other supply is first used after disabling.
func (c *control) syncOverlay() error {
	if c.r.Online == nil {
		return nil
	}
	src := supply(&c.r)
	record := &c.cfg.Changes[src]
	p := &c.r.Policy
	if !c.cfg.SyncPower && record.Written == "" {
		return nil
	}
	if reason := conflict(*p); reason != "" {
		return errors.New("电源联动暂停 · " + reason)
	}
	target := overlayFor(c.r.Firmware.Mode)
	if !c.cfg.SyncPower {
		if p.Overlay != record.Written {
			*record = overlayChange{}
			return c.persist()
		}
		target = record.Original
	}
	if target == "" || p.Overlay == target {
		return nil
	}
	if c.cfg.SyncPower {
		prev := *record
		if record.Written != p.Overlay {
			record.Original = p.Overlay
		}
		record.Written = target
		if err := c.persist(); err != nil {
			*record = prev
			return err
		}
		if err := c.sys.SetOverlay(src == 1, *p, target); err != nil {
			*record = prev
			return errors.Join(err, c.persist())
		}
	} else {
		if err := c.sys.SetOverlay(src == 1, *p, target); err != nil {
			return err
		}
		*record = overlayChange{}
	}
	p.Overlay = target
	return c.persist()
}

func (c *control) wake(on bool) error {
	p := &c.r.Policy
	if on {
		if p.LidAC == nil || p.Scheme == "" {
			return errors.New("无法读取接电合盖策略")
		}
		if *p.LidAC != 0 {
			if c.cfg.Lid.Plan != "" {
				return errors.New("请先恢复上次合盖策略")
			}
			c.cfg.Lid = lidChange{p.Scheme, *p.LidAC}
			if err := c.persist(); err != nil {
				c.cfg.Lid = lidChange{}
				return err
			}
			if err := c.sys.SetLid(p.Scheme, *p.LidAC, 0); err != nil {
				// Only undo a write that reached Windows. A failed precondition
				// means the current value may belong to another application.
				if errors.Is(err, hw.ErrLidApplied) {
					return errors.Join(err, c.wake(false))
				}
				c.cfg.Lid = lidChange{}
				return errors.Join(err, c.persist())
			}
			v := 0
			p.LidAC = &v
		}
		c.state.Awake = true
		return nil
	}
	c.state.Awake = false
	rec := c.cfg.Lid
	if rec.Plan == "" {
		return nil
	}
	current := p.LidAC
	if c.r.Source == "live" {
		current = hw.ReadLid(rec.Plan)
	}
	if current == nil {
		return errors.New("合盖策略暂不可用，保留恢复记录")
	}
	if *current == 0 {
		if err := c.sys.SetLid(rec.Plan, 0, rec.Original); err != nil {
			return err
		}
		if rec.Plan == p.Scheme {
			p.LidAC = &rec.Original
		}
	}
	c.cfg.Lid = lidChange{}
	return c.persist()
}

func (c *control) travel(ctx context.Context, on bool) error {
	cfg := &c.cfg
	goal := cfg.Threshold
	if on {
		if c.r.Online == nil || !*c.r.Online {
			return errors.New("出行充电需要接入电源")
		}
		if c.r.Firmware.LimitState != hw.OK || c.r.Firmware.Limit != cfg.Threshold || cfg.TravelGoal <= cfg.Threshold {
			return errors.New("请先启用基础充电保护")
		}
		goal = cfg.TravelGoal
	}
	// Save intent before a temporary raise so a restart can undo it.
	old := *cfg
	cfg.Target = cfg.Threshold
	cfg.Traveling = on
	cfg.TravelNotified = false
	if err := c.persist(); err != nil {
		*cfg = old
		return err
	}
	if c.r.Firmware.LimitState != hw.OK {
		return errors.New("无法读取充电上限")
	}
	next, err := c.io.Firmware(ctx, c.r.Firmware, "", goal)
	c.r.Firmware = next
	if err != nil && on {
		cfg.Traveling = false
		return errors.Join(err, c.persist())
	}
	return err
}
func (c *control) restoreLimit(ctx context.Context) error {
	cfg := &c.cfg
	target := cfg.Target
	if cfg.Traveling {
		if c.r.Online == nil {
			return errors.New("供电未知，已暂停出行充电恢复")
		}
		if *c.r.Online && cfg.TravelGoal > cfg.Threshold {
			if c.r.Firmware.Limit == cfg.TravelGoal {
				return nil
			}
			if c.r.Firmware.LimitState != hw.OK {
				return errors.New("出行充电回读不可用")
			}
			next, err := c.io.Firmware(ctx, c.r.Firmware, "", cfg.TravelGoal)
			c.r.Firmware = next
			return err
		}
		cfg.Traveling = false
		cfg.TravelNotified = false
		target = cfg.Threshold
		if err := c.persist(); err != nil {
			return err
		}
	}
	if target != 0 && c.r.Firmware.Limit != target {
		return c.firmware(ctx, "", target, false)
	}
	return nil
}

func (c *control) alerts(now time.Time) error {
	cfg, r, s := &c.cfg, &c.r, &c.state
	if r.Online == nil {
		return nil
	}
	if !*r.Online || !cfg.SoftAlert {
		s.Reminders = 0
		s.Next = time.Time{}
	}
	if !*r.Online || r.Percent == nil {
		return nil
	}
	if cfg.Traveling && !cfg.TravelNotified && r.Firmware.LimitState == hw.OK && r.Firmware.Limit == cfg.TravelGoal {
		goal := cfg.TravelGoal
		if goal != 100 {
			goal--
		}
		if *r.Percent >= goal {
			s.Alert = fmt.Sprintf("出行充电已达 %d%%，可以拔电", *r.Percent)
			cfg.TravelNotified = true
			return c.persist()
		}
	} else if !cfg.Traveling && cfg.SoftAlert && (cfg.ChargeRejected || r.Firmware.LimitState == hw.Rejected) && *r.Percent >= cfg.SoftLimit && !now.Before(s.Next) && s.Reminders <= cfg.RepeatMax {
		s.Alert = fmt.Sprintf("电量 %d%% · 软件提醒不会停止充电，请拔电", *r.Percent)
		s.Reminders++
		s.Next = now.Add(time.Duration(cfg.RepeatMin) * time.Minute)
	}
	return nil
}
func charger(f hw.Firmware, weak int) string {
	if !f.AdapterKnown {
		return "充电器功率未知"
	}
	if f.AdapterWatts == 0 {
		return "未检测到 PD 协商功率"
	}
	label := "PD 协商"
	if f.AdapterWatts < weak {
		label = "弱充"
	}
	return fmt.Sprintf("%s %d W", label, f.AdapterWatts)
}

func chargerBadge(r *hw.Report, weak int) string {
	if r.Online == nil || !*r.Online || !r.Firmware.AdapterKnown {
		return ""
	}
	if r.Firmware.AdapterWatts == 0 {
		return "?"
	}
	if r.Firmware.AdapterWatts < weak {
		return "!"
	}
	return ""
}

func powerStatus(r *hw.Report, onBattery bool) string {
	label := "电源 · 已接电源"
	if onBattery {
		label = "电源 · 电池供电"
	}
	if r == nil {
		return label
	}
	if r.Percent != nil {
		label += fmt.Sprintf(" · %d%%", *r.Percent)
	}
	if !onBattery && r.Firmware.LimitState == hw.OK {
		label += " · 上限 " + r.Firmware.LimitLabel()
	}
	return label
}
