package hardware

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrRejected = errors.New("固件拒绝该设置")
	ErrChanged  = errors.New("设备状态已变化，请刷新后重试")
	ErrAccess   = errors.New("请以管理员身份运行")
)

var Modes = []string{"节能", "静音", "均衡", "智能", "高性能", "全速"}
var Thresholds = []int{40, 50, 60, 70, 80}

func modeCode(name string) int {
	for _, v := range []byte{1, 2, 3, 4, 9, 10} {
		if modeName(v) == name {
			return int(v)
		}
	}
	return -1
}

func chargeCode(percent int) int {
	switch percent {
	case 100:
		return 0
	case 80:
		return 1
	case 40, 50, 60, 70:
		return (120 - percent) / 10
	}
	return -1
}

// Build the write from known numeric values only. The script rechecks the
// old value and dialect in the same session before sending a SET.
func parameters(f Firmware, mode string, limit int) (string, error) {
	if f.Dialect != "Classic" && f.Dialect != "Echo" {
		return "", ErrChanged
	}
	op, old, want := 8, modeCode(f.Mode), modeCode(mode)
	if mode == "" {
		if f.Dialect != "Classic" || f.LimitState != OK {
			return "", ErrChanged
		}
		op, old, want = 16, chargeCode(f.Limit), chargeCode(limit)
	} else if limit != 0 || f.ModeState != OK {
		return "", ErrChanged
	}
	if old < 0 || want < 0 {
		return "", ErrChanged
	}
	echo := 0
	if f.Dialect == "Echo" {
		echo = 1
	}
	return fmt.Sprintf("$op=%d; $old=%d; $want=%d; $echoMode=%d\n", op, old, want, echo), nil
}

// Only an explicit refusal or a stable, known Echo readback is evidence
// for mode visibility learning. A timeout or malformed reply is not.
func verify(before Firmware, r reply, mode string, limit int) (Firmware, error) {
	f := decode(r)
	if r.Outcome == "changed" {
		return f, ErrChanged
	}
	if r.Outcome == "rejected" {
		return f, ErrRejected
	}
	if r.Outcome != "sent" && r.Outcome != "same" {
		return f, fmt.Errorf("固件写入未确认（%s）", r.Status)
	}
	if f.Dialect != before.Dialect {
		return f, ErrChanged
	}
	if mode != "" && f.ModeState == OK {
		if f.Mode == mode {
			return f, nil
		}
		if f.Dialect == "Echo" && f.Mode == before.Mode && r.Outcome == "sent" {
			return f, ErrRejected
		}
	}
	if mode == "" && f.LimitState == OK && f.Limit == limit {
		return f, nil
	}
	return f, errors.New("固件回读与目标不符")
}

type Controller interface {
	SetCurtain(context.Context, Device, CurtainValue, CurtainValue) (CurtainValue, error)
	Firmware(context.Context, Firmware, string, int) (Firmware, error)
	Toggle(context.Context, Device, bool, bool) (Device, error)
}

type System struct{}

func virtual(id string) bool {
	id = strings.ToUpper(id)
	return strings.HasPrefix(id, "VHF\\") || strings.HasPrefix(id, "ROOT\\") || strings.HasPrefix(id, "SWD\\") || strings.Contains(id, "HID_DEVICE_SYSTEM_VHF")
}

func usable(id, parent string) bool {
	// Always target the HID collection, never the parent (including PCI).
	return strings.HasPrefix(strings.ToUpper(id), "HID\\") && len(id) > 4 && parent != "" && !virtual(id) && !virtual(parent)
}

func usage(ids []string) string {
	var kind string
	for _, id := range ids {
		for suffix, k := range map[string]string{"UP:000D_U:0004": "touchscreen", "UP:000D_U:0005": "touchpad"} {
			u := strings.ToUpper(strings.TrimSpace(id))
			if strings.HasSuffix(u, suffix) && (u == suffix || strings.ContainsRune("_&\\", rune(u[len(u)-len(suffix)-1]))) {
				if kind != "" && kind != k {
					return ""
				}
				kind = k
			}
		}
	}
	return kind
}
