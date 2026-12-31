package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

// EventDetail[1] identifies the key, [2] is a state, not another key.
var vendorCodes = map[byte]string{
	0x25: "miDown", 0x26: "miUp", 0x18: "miDown", 0x19: "miUp",
	0x01: "projection", 0x02: "screenshot", 0x03: "taskView", 0x1b: "settings",
	0x23: "ai", 0x24: "aiUp", 0x21: "mic", 0x05: "backlight",
	0x06: "touchpadState", 0x10: "touchpadToggle", 0x07: "fnLock", 0x09: "capsLock",
	0x16: "performance", 0x0b: "calculator", 0x0c: "lowPower", 0x0d: "numLock",
	0x13: "refreshRate", 0x1a: "refreshRate", 0x17: "winKeyLock", 0xa0: "cameraPrivacy",
}

// Keep settings comparable while allowing named overrides in settings.json.
type keyCodes [256]string

func (k keyCodes) MarshalJSON() ([]byte, error) {
	out := map[string]string{}
	for code, name := range k {
		if name != "" {
			out[name] = fmt.Sprintf("0x%02X", code)
		}
	}
	return json.Marshal(out)
}
func (k *keyCodes) UnmarshalJSON(data []byte) error {
	var values map[string]string
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	var result keyCodes
	for name, raw := range values {
		base := 10
		raw = strings.TrimSpace(strings.ToLower(raw))
		if strings.HasPrefix(raw, "0x") {
			base = 16
			raw = raw[2:]
		}
		n, err := strconv.ParseUint(raw, base, 8)
		if err != nil || result[n] != "" {
			return fmt.Errorf("无效或重复的键码 %s", raw)
		}
		for _, assigned := range result {
			if strings.EqualFold(assigned, name) {
				return fmt.Errorf("重复键名 %s", name)
			}
		}
		for _, slot := range vendorCodes {
			if strings.EqualFold(slot, name) {
				result[n] = slot
				break
			}
		}
		if result[n] == "" {
			return fmt.Errorf("未知键名 %s", name)
		}
	}
	*k = result
	return nil
}
func (k *keyCodes) kind(code byte) string {
	if name := k[code]; name != "" {
		return name
	}
	name := vendorCodes[code]
	if name == "" {
		return ""
	}
	for _, assigned := range k {
		if assigned == name {
			return ""
		}
	}
	return name
}

const copilotChord = "Super+Shift+F23"

func (a *panel) syncCopilot() {
	wanted := a.running && !a.sleeping && a.writable() && a.cfg.Peek().activeAction(a.cfg.Peek().Bindings[copilotKey]) != "无动作"
	if wanted == a.copilotRegistered {
		return
	}
	if wanted {
		err := mygo.GlobalShortcut.Register(copilotChord, func() {
			if a.copilotRegistered && a.writable() && !a.locked {
				a.trigger(copilotKey)
			}
		})
		if err != nil {
			a.message.Set("Copilot 快捷键已被占用")
			return
		}
	} else {
		mygo.GlobalShortcut.Unregister(copilotChord)
	}
	a.copilotRegistered = wanted
}

var lockNames = []string{"Caps Lock", "Num Lock", "Fn 锁", "Windows 键锁"}

func (a *panel) hardwareKey(e hw.KeyEvent) {
	cfg := a.cfg.Peek()
	if e.Status != "" {
		if e.Status == "offline" {
			a.gesture.reset()
		}
		if !cfg.MiDisabled {
			if e.Status == "ready" {
				a.watcher.Set("已连接")
			} else {
				a.watcher.Set("未连接，稍后重试")
			}
		}
		return
	}
	if a.sleeping || a.locked || a.source.Peek() == hw.Live && !a.writable() {
		return
	}
	kind := cfg.KeyCodes.kind(e.Code)
	// Older firmware sometimes sends just the code. Never infer a
	// microphone state or projection command from an absent byte.
	if e.MissingValue {
		switch kind {
		case "miDown", "miUp", "ai", "aiUp", "settings", "refreshRate", "screenshot", "calculator", "taskView", "performance", "lowPower":
		default:
			return
		}
	}
	value := e.Value
	state := "关闭"
	if value != 0 {
		state = "开启"
	}
	switch kind {
	case "miDown", "miUp":
		if !cfg.MiDisabled {
			a.gesture.input(kind == "miDown", cfg, a.post, a.trigger)
		}
	case "settings":
		a.trigger(settingsKey)
	case "ai":
		a.trigger(assistantKey)
	case "aiUp":
		return
	case "projection":
		if value == 0 {
			a.trigger(projectionKey)
		} else {
			a.feedback("投影 · 请检查外接显示器")
		}
	case "refreshRate":
		a.runAction("循环刷新率", hw.LaunchTarget{})
	case "screenshot", "calculator", "taskView":
		a.runAction(map[string]string{"screenshot": "截图", "calculator": "计算器", "taskView": "任务视图"}[kind], hw.LaunchTarget{})
	case "touchpadToggle":
		a.runAction("触控板", hw.LaunchTarget{})
	case "touchpadState":
		if !cfg.Pad.Hidden {
			a.feedback("触控板 · " + state)
		}
	case "lowPower":
		a.feedback("供电功率不足")
	case "backlight":
		switch {
		case value == 128:
			state = "自动"
		case value > 10:
			return
		case value > 0:
			state = fmt.Sprintf("%d%%", value*10)
		}
		a.feedback("键盘背光 · " + state)
	case "capsLock", "numLock", "fnLock", "winKeyLock":
		i := map[string]int{"capsLock": 0, "numLock": 1, "fnLock": 2, "winKeyLock": 3}[kind]
		if !cfg.OSD.Hidden[i] {
			a.feedback(lockNames[i] + " · " + state)
		}
	case "mic":
		if value > 1 {
			return
		}
		mute := value == 0
		if a.writable() {
			if _, err := hw.Microphone(&mute); err != nil {
				a.feedback("麦克风同步失败 · " + err.Error())
				return
			}
		}
		if mute {
			a.feedback("麦克风 · 已静音")
		} else {
			a.feedback("麦克风 · 已开启")
		}
	case "performance":
		a.refreshMode()
	default:
		line := fmt.Sprintf("%s · 未映射 0x%02X  值 0x%02X", time.Now().Format("15:04:05"), e.Code, value)
		if len(a.keyLog) >= 32 {
			a.keyLog = a.keyLog[1:]
		}
		a.keyLog = append(a.keyLog, line)
		a.lastKey.Set(line)
	}
}

func (a *panel) refreshMode() {
	if !a.writable() {
		return
	}
	if a.busy.Peek() {
		a.modePending = true
		return
	}
	a.modePending = false
	a.worker(func(ctx context.Context, c *control) (string, error) {
		return c.confirmMode(hw.ReadMode(ctx))
	})
}

func (c *control) confirmMode(f hw.Firmware) (string, error) {
	old := &c.r.Firmware
	if f.ModeState != hw.OK || f.Mode == "" || f.Dialect != old.Dialect {
		return "", hw.ErrChanged
	}
	if f.Mode == old.Mode {
		return "", nil
	}
	old.Mode, old.ModeState = f.Mode, f.ModeState
	c.cfg.LastMode = f.Mode
	if err := c.persist(); err != nil {
		return "", err
	}
	return "性能模式 · " + f.Mode, c.syncOverlay()
}
