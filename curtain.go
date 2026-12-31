package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

var curtainSizes = []int{8, 10, 12, 15, 20}

type curtainSettings struct {
	MM             int
	Active         bool
	Original, Last hw.CurtainValue
}

func (p curtainSettings) valid() bool {
	return slices.Contains(curtainSizes, p.MM) && (!p.Active || p.Last.Exists && p.Last.Value == uint32(p.MM*100))
}

func (a *panel) curtain(on bool, mm int) {
	if a.source.Peek() == hw.Live && !a.writable() {
		a.feedback("请以管理员身份调整触控板")
		return
	}
	if !a.busy.Peek() {
		a.pad.stop()
	}
	a.worker(func(ctx context.Context, c *control) (string, error) { return c.setCurtain(ctx, on, mm) })
}

func (c *control) setCurtain(ctx context.Context, on bool, mm int) (string, error) {
	previous := c.cfg.Curtain
	info := &c.r.Touchpad
	i, state := c.r.PhysicalIndex("touchpad")
	if !slices.Contains(curtainSizes, mm) || state != hw.OK || info.State != hw.OK || c.r.Devices[i].Problem != 0 {
		return "", hw.ErrChanged
	}
	if !on && !previous.Active {
		return "", nil
	}
	old := info.Bottom
	if previous.Active && old != previous.Last {
		if on {
			return "", errors.New("系统设置已变化，请先关闭防误触")
		}
		c.cfg.Curtain = curtainSettings{MM: mm}
		return "已保留外部触控板设置", c.persist()
	}
	next := curtainSettings{MM: mm}
	want := previous.Original
	msg := "已恢复触控板底部设置"
	if on {
		want = hw.CurtainValue{Exists: true, Value: uint32(mm * 100)}
		next.Active = true
		next.Last = want
		next.Original = old
		if previous.Active {
			next.Original = previous.Original
		}
		msg = fmt.Sprintf("底部防误触 · %d mm", mm)
	}
	// Save recovery information before changing HKLM. When disabling,
	// keep the current record until the original setting has been restored.
	if on {
		c.cfg.Curtain = next
		if err := c.persist(); err != nil {
			c.cfg.Curtain = previous
			return "", err
		}
	}
	var err error
	if old != want {
		info.Bottom, err = c.io.SetCurtain(ctx, c.r.Devices[i], old, want)
		if info.Bottom != want || errors.Is(err, hw.ErrChanged) {
			c.cfg.Curtain = previous
			return "", errors.Join(hw.ErrChanged, err, c.persist())
		}
	}
	c.cfg.Curtain = next
	if !on {
		err = errors.Join(err, c.persist())
	}
	return msg, err
}
