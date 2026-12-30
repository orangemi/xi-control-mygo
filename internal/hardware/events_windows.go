package hardware

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"time"
)

// An ephemeral, process-local WMI subscription. Read only the two Mi
// events, and stop watching when the user switches away from live mode.
const miScript = `
$owner = [Diagnostics.Process]::GetProcessById($ownerId)
Register-WmiEvent -Namespace root\wmi -Class HID_EVENT20 -SourceIdentifier MiKey | Out-Null
try {
    [Console]::WriteLine('ready')
    while (!$owner.HasExited) {
        $evt = Wait-Event -SourceIdentifier MiKey -Timeout 10
        if ($null -eq $evt) { continue }
        try {
            $bytes = $evt.SourceEventArgs.NewEvent.EventDetail
            if ($bytes.Length -ge 2) {
                if ($bytes[1] -eq 0x25) { [Console]::WriteLine('down') }
                if ($bytes[1] -eq 0x26) { [Console]::WriteLine('up') }
            }
        } finally { Remove-Event -EventIdentifier $evt.EventIdentifier }
    }
} finally { Unregister-Event -SourceIdentifier MiKey }
`

func watchOnce(ctx context.Context, emit func(string)) {
	cmd, err := powershell(ctx, "$ownerId="+strconv.Itoa(os.Getpid())+"\n"+miScript)
	if err != nil {
		return
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if cmd.Start() != nil {
		return
	}
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		switch lines.Text() {
		case "ready", "down", "up":
			emit(lines.Text())
		}
	}
	cmd.Wait()
}

func WatchMi(ctx context.Context, emit func(string)) {
	if !Elevated() {
		return
	}
	for ctx.Err() == nil {
		watchOnce(ctx, emit)
		if ctx.Err() != nil {
			return
		}
		emit("offline")
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
