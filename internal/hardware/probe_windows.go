package hardware

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed inventory.ps1
var inventoryScript string

//go:embed firmware.ps1
var firmwareScript string

func powershell(ctx context.Context, script string) (*exec.Cmd, error) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	exe := filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe")
	// Explicit UTF-8 without BOM, including on localized Windows PowerShell 5.1.
	const prelude = `[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
`
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", prelude+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = sys
	cmd.WaitDelay = time.Second
	return cmd, nil
}

func query(ctx context.Context, script string, dest any) State {
	cmd, err := powershell(ctx, script)
	if err != nil {
		return Failed
	}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return Timeout
	}
	if err != nil || json.Unmarshal(out, dest) != nil {
		return Failed
	}
	return OK
}

func systemProbe() Reader {
	return Probe{
		Inventory: func(ctx context.Context) Inventory {
			var inv Inventory
			if state := query(ctx, inventoryScript, &inv); state != OK {
				return Inventory{HID: state, Issues: []string{"设备检测" + state.String()}}
			}
			inv.Display = display()
			inv.Policy = policy(inv.Online)
			inv.HID = OK
			var err error
			inv.Devices, err = collections(nil)
			if err != nil {
				inv.HID = Failed
				inv.Issues = append(inv.Issues, err.Error())
			}
			if i, st := inv.PhysicalIndex("touchpad"); st == OK {
				inv.Touchpad = padInfo()
				if d := inv.Devices[i]; d.Problem == 0 {
					detectPad(d, &inv.Touchpad)
				}
			} else {
				inv.Touchpad.State = st
			}
			return inv
		},
		Firmware: func(ctx context.Context) Firmware {
			var raw reply
			if state := query(ctx, "$sensors=$true\n"+firmwareScript, &raw); state != OK {
				return unavailable(state)
			}
			return decode(raw)
		},
	}
}

func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

func (System) Firmware(ctx context.Context, before Firmware, mode string, limit int) (Firmware, error) {
	if !Elevated() {
		return before, ErrAccess
	}
	vars, err := parameters(before, mode, limit)
	if err != nil {
		return before, err
	}
	var raw reply
	if s := query(ctx, vars+firmwareScript, &raw); s != OK {
		return unavailable(s), fmt.Errorf("写入结果未知 · %s", s)
	}
	f, err := verify(before, raw, mode, limit)
	f.AdapterKnown, f.AdapterWatts, f.Health = before.AdapterKnown, before.AdapterWatts, before.Health
	return f, err
}

func ReadMode(ctx context.Context) Firmware {
	var raw reply
	if st := query(ctx, firmwareScript, &raw); st != OK {
		return unavailable(st)
	}
	return decode(raw)
}
