// Package hardware handles read-only snapshots and verified Windows controls.
package hardware

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type State string

const (
	OK          State = "ok"
	Missing     State = "missing"
	Ambiguous   State = "ambiguous"
	Denied      State = "denied"
	Timeout     State = "timeout"
	Failed      State = "error"
	Unknown     State = "unknown"
	Rejected    State = "rejected"
	Unsupported State = "unsupported"
)

func (s State) String() string {
	switch s {
	case OK:
		return "可用"
	case Ambiguous:
		return "多个候选"
	case Missing:
		return "未检测到"
	case Denied:
		return "需要管理员权限"
	case Timeout:
		return "读取超时"
	case Failed:
		return "读取失败"
	case Rejected:
		return "固件拒绝"
	case Unsupported:
		return "不支持"
	default:
		return "未知"
	}
}

type Device struct {
	Instance string `json:"-"`
	Kind     string
	Virtual  bool
	Problem  int // Windows ConfigManagerErrorCode. 22 means disabled.
}

func (d Device) Status() string {
	switch d.Problem {
	case 0:
		return "已开启"
	case 22:
		return "已禁用"
	default:
		return fmt.Sprintf("设备状态码 %d", d.Problem)
	}
}

type Inventory struct {
	Environment
	Boot                                  string `json:"-"`
	Model, Board, BIOS                    string
	Percent                               *int
	Online, Charging                      *bool
	HID                                   State
	Devices                               []Device
	Panel, Brightness, Light, Temperature State
	// Failures are scoped so a missing provider never erases other readings.
	Issues []string
}

// PhysicalIndex returns only an unambiguous physical collection. Never
// select a device by enumeration order when two candidates match.
func (i Inventory) PhysicalIndex(kind string) (int, State) {
	if i.HID != OK {
		return -1, i.HID
	}
	found := -1
	for idx, d := range i.Devices {
		if d.Virtual || d.Kind != kind {
			continue
		}
		if found >= 0 {
			return -1, Ambiguous
		}
		found = idx
	}
	if found < 0 {
		return -1, Missing
	}
	return found, OK
}

func (i Inventory) DeviceStatus(kind string) string {
	idx, status := i.PhysicalIndex(kind)
	if status != OK {
		return status.String()
	}
	return i.Devices[idx].Status()
}

func (i Inventory) Battery() string {
	pct := "—"
	if i.Percent != nil {
		pct = fmt.Sprintf("%d%%", *i.Percent)
	}
	source := "供电未知"
	switch {
	case i.Charging != nil && *i.Charging:
		source = "充电中"
	case i.Online != nil && *i.Online:
		source = "已接电源"
	case i.Online != nil:
		source = "电池供电"
	}
	return pct + " · " + source
}

type Report struct {
	Source string
	Time   time.Time
	Inventory
	Firmware Firmware
}

func (r Report) JSON() []byte {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

type Reader interface {
	Read(context.Context) Report
}

// A slow vendor call must not block other hardware checks.
type Probe struct {
	Inventory func(context.Context) Inventory
	Firmware  func(context.Context) Firmware
}

func (p Probe) Read(ctx context.Context) Report {
	ch := make(chan Firmware, 1)
	go func() { ch <- p.Firmware(ctx) }()
	return Report{Source: "live", Time: time.Now(), Inventory: p.Inventory(ctx), Firmware: <-ch}
}
