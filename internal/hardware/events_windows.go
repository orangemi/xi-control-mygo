package hardware

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"time"
)

// An ephemeral, process-local WMI subscription. Read only recognized vendor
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
                if ($bytes[1] -in 0x13,0x1A) { [Console]::WriteLine('rate') }
                if ($bytes[1] -eq 0x1B) { [Console]::WriteLine('settings') }
                if ($bytes[1] -eq 0x23) { [Console]::WriteLine('assistant') }
                if ($bytes[1] -eq 0x01) { [Console]::WriteLine('projection') }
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
		case "ready", "down", "up", "rate", "settings", "assistant", "projection":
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

// One short-lived stream while a policy or a meter is active. Avoid
// launching two PowerShell processes and scanning all HID nodes every tick.
const sampleScript = `
$owner=[Diagnostics.Process]::GetProcessById($ownerId)
try { $sensor=[Windows.Devices.Sensors.LightSensor,Windows.Devices.Sensors,ContentType=WindowsRuntime]::GetDefault() } catch {}
while (!$owner.HasExited) {
    $m=@{}
    if ($fast) {
        try {
            $active=@(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness | Where-Object Active)
            if ($active.Count -eq 1) { $m.Bright=[int]$active[0].CurrentBrightness }
        } catch {}
        try {
            $reading=$sensor.GetCurrentReading()
            if ($reading) { $m.Lux=[double]$reading.IlluminanceInLux }
        } catch {}
    }
    try {
        $r=[Windows.Devices.Power.Battery,Windows.Devices.Power,ContentType=WindowsRuntime]::AggregateBattery.GetReport()
        $m.BatteryMW=$r.ChargeRateInMilliwatts
        if ($r.FullChargeCapacityInMilliwattHours -gt 0 -and $null -ne $r.RemainingCapacityInMilliwattHours) {
            $m.Percent=[Math]::Min(100,[int][Math]::Floor(100.0*$r.RemainingCapacityInMilliwattHours/$r.FullChargeCapacityInMilliwattHours))
        }
    } catch {}
    if ($null -eq $m.Percent) {
        try { $m.Percent=(Get-CimInstance Win32_Battery | Select-Object -First 1).EstimatedChargeRemaining } catch {}
    }
    [Console]::WriteLine(($m | ConvertTo-Json -Compress))
    if ($fast){ Start-Sleep -Seconds 2 } else { Start-Sleep -Seconds 15 }
}
`

func Samples(ctx context.Context, fast bool, emit func(Sample)) {
	prefix := "$ownerId=" + strconv.Itoa(os.Getpid()) + "; $fast=$" + strconv.FormatBool(fast) + "\n"
	cmd, err := powershell(ctx, prefix+sampleScript)
	if err != nil {
		return
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	lines := bufio.NewScanner(pipe)
	for lines.Scan() {
		var m Sample
		if json.Unmarshal(lines.Bytes(), &m) != nil {
			continue
		}
		if fast {
			m.Display = display()
			if v := readIndex(activeScheme(), video, adaptiveSetting, samePower(true)); v != nil {
				enabled := *v != 0
				m.Adaptive = &enabled
			}
		}
		emit(m)
	}
	cmd.Wait()
}
