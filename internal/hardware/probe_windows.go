package hardware

import (
	"context"
	_ "embed"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Only these two fixed, embedded queries run. No user input, profiles,
// temporary scripts or changes to the machine's execution policy.
//
//go:embed inventory.ps1
var inventoryScript string

//go:embed firmware.ps1
var firmwareScript string

func query(ctx context.Context, script string, dest any) State {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return Failed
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
			return inv
		},
		Firmware: func(ctx context.Context) Firmware {
			var raw reply
			if state := query(ctx, firmwareScript, &raw); state != OK {
				return unavailable(state)
			}
			return decode(raw)
		},
	}
}
