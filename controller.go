package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type control struct {
	io   hw.Controller
	save func(settings) error
	cfg  settings
	r    hw.Report
}

func (c *control) persist() error {
	if err := c.save(c.cfg); err != nil {
		return fmt.Errorf("保存设置失败：%w", err)
	}
	return nil
}

func (c *control) firmware(ctx context.Context, mode string, limit int, manual bool) error {
	r := &c.r
	before := r.Firmware
	if mode != "" {
		if before.ModeState != hw.OK {
			return errors.New(before.ModeLabel())
		}
		if !slices.Contains(c.cfg.visible(r, supply(r)), mode) {
			return errors.New("当前供电下模式不可见")
		}
	} else if before.LimitState != hw.OK {
		return errors.New(before.LimitLabel())
	}
	next, err := c.io.Firmware(ctx, before, mode, limit)
	r.Firmware = next
	if err != nil {
		if mode != "" && manual && r.Online != nil && errors.Is(err, hw.ErrRejected) {
			c.cfg.Rejected[supply(r)] |= bit(mode)
			return errors.Join(err, c.persist())
		}
		return err
	}
	if mode != "" {
		c.cfg.Rejected[supply(r)] &= ^bit(mode)
	} else {
		c.cfg.Target = limit
		if limit < 100 {
			c.cfg.Threshold = limit
		}
	}
	return c.persist()
}

func (c *control) device(ctx context.Context, kind string, enable bool) error {
	i, state := c.r.PhysicalIndex(kind)
	if state != hw.OK {
		return errors.New(state.String())
	}
	d := c.r.Devices[i]
	pref := c.cfg.touch(kind)
	if d.Instance == "" || d.Virtual || c.r.Boot == "" {
		return hw.ErrChanged
	}
	if (enable && d.Problem != 22) || (!enable && d.Problem != 0) {
		return hw.ErrChanged
	}
	changed, err := c.io.Toggle(ctx, d, enable, false)
	if err != nil && !errors.Is(err, hw.ErrChanged) && !errors.Is(err, hw.ErrAccess) && ctx.Err() == nil {
		// Before a persistent disable, store enough information to undo it
		// after reboot even if the process terminates between calls.
		previous := pref.Owned
		if !enable {
			pref.Owned = ownership{d.Instance, c.r.Boot, true}
			if err := c.persist(); err != nil {
				pref.Owned = previous
				return err
			}
		}
		changed, err = c.io.Toggle(ctx, d, enable, true)
		if err != nil {
			pref.Owned = previous
			return errors.Join(err, c.persist())
		}
	} else if err == nil && !enable {
		pref.Owned = ownership{d.Instance, c.r.Boot, false}
	}
	if err != nil {
		return err
	}
	c.r.Devices[i] = changed
	if enable {
		pref.Owned = ownership{}
	}
	return c.persist()
}

func (c *control) restoreDevice(ctx context.Context, kind string) error {
	pref := c.cfg.touch(kind)
	rec := pref.Owned
	if rec.Instance == "" || rec.Boot == "" || c.r.Boot == "" {
		return nil
	}
	i, state := c.r.PhysicalIndex(kind)
	if state != hw.OK {
		return fmt.Errorf("设备恢复暂停 · %s", state)
	}
	d := c.r.Devices[i]
	if !strings.EqualFold(rec.Instance, d.Instance) {
		return hw.ErrChanged
	}
	if d.Problem != 0 && d.Problem != 22 {
		return errors.New(d.Status())
	}
	if d.Problem == 0 {
		if rec.Boot != c.r.Boot && !rec.Persistent && pref.KeepOff && !pref.Hidden {
			return c.device(ctx, kind, false)
		}
		pref.Owned = ownership{}
		return c.persist()
	}
	if rec.Boot == c.r.Boot {
		return nil
	}
	if !rec.Persistent {
		// A temporary change cannot account for a still-disabled collection
		// after a reboot. Respect the external decision.
		pref.Owned = ownership{}
		return c.persist()
	}
	if pref.KeepOff && !pref.Hidden {
		pref.Owned.Boot = c.r.Boot
		return c.persist()
	}
	return c.device(ctx, kind, true)
}

func (c *control) reconcile(ctx context.Context, boot, restoreCharge bool) error {
	previous := c.cfg
	c.cfg.identify(&c.r)
	if c.r.Board == "" || c.r.BIOS == "" {
		return errors.New("无法确认机型，未恢复设置")
	}
	if previous != c.cfg {
		if err := c.persist(); err != nil {
			return err
		}
	}
	var issues []error
	for _, kind := range []string{"touchscreen", "touchpad"} {
		rec := c.cfg.touch(kind).Owned
		if !boot && rec.Boot != c.r.Boot {
			continue
		}
		if err := c.restoreDevice(ctx, kind); err != nil {
			issues = append(issues, err)
		}
	}
	if target := c.cfg.Target; restoreCharge && target != 0 && c.r.Firmware.Limit != target {
		if err := c.firmware(ctx, "", target, false); err != nil {
			issues = append(issues, err)
		}
	}
	return errors.Join(issues...)
}

func (c *control) perform(ctx context.Context, action string) (string, error) {
	r := &c.r
	r.Time = time.Now()
	switch action {
	case "touchscreen", "touchpad":
		if c.cfg.touch(action).Hidden {
			return "", errors.New("该功能已隐藏")
		}
		i, state := r.PhysicalIndex(action)
		if state != hw.OK {
			return "", errors.New(state.String())
		}
		enable := r.Devices[i].Problem == 22
		err := c.device(ctx, action, enable)
		return deviceName(action) + r.DeviceStatus(action), err
	case "保护", "充满":
		limit := c.cfg.Threshold
		if action == "充满" {
			limit = 100
		}
		err := c.firmware(ctx, "", limit, true)
		return "充电上限 · " + r.Firmware.LimitLabel(), err
	default:
		err := c.firmware(ctx, action, 0, true)
		return "性能模式 · " + r.Firmware.ModeLabel(), err
	}
}
func deviceName(kind string) string {
	if kind == "touchscreen" {
		return "触摸屏"
	}
	return "触控板"
}
