# Keep optional providers independent. Do not collect serials or instance IDs.
$inv = @{Issues=@(); Devices=@()}
function Check($name, [scriptblock]$read) {
    try { & $read } catch {
        if ($name -in 'HID','Panel','Brightness','Light','Temperature') {
            $inv[$name] = if ($_.CategoryInfo.Category -eq 'PermissionDenied') { 'denied' } else { 'error' }
        }
        $inv.Issues += "$name ($($_.CategoryInfo.Category))"
    }
}

Check 'ComputerSystem' { $inv.Model = (Get-CimInstance Win32_ComputerSystem).Model }
Check 'BaseBoard' { $inv.Board = (Get-CimInstance Win32_BaseBoard).Product }
Check 'BIOS' { $inv.BIOS = (Get-CimInstance Win32_BIOS).SMBIOSBIOSVersion }
Check 'Battery' {
    $b = Get-CimInstance Win32_Battery | Select-Object -First 1
    if ($null -ne $b.EstimatedChargeRemaining -and $b.EstimatedChargeRemaining -le 100) {
        $inv.Percent = [int]$b.EstimatedChargeRemaining
    }
}
Check 'BatteryStatus' {
    $b = Get-CimInstance -Namespace root/wmi -ClassName BatteryStatus | Select-Object -First 1
    if ($null -ne $b) {
        $inv.Online = $b.PowerOnline
        $inv.Charging = $b.Charging
        if ($b.Charging -and $b.ChargeRate -gt 0 -and $b.ChargeRate -lt 1000000) { $inv.BatteryMW = [int]$b.ChargeRate }
        elseif ($b.Discharging -and $b.DischargeRate -gt 0 -and $b.DischargeRate -lt 1000000) { $inv.BatteryMW = -[int]$b.DischargeRate }
        elseif (!$b.Charging -and !$b.Discharging) { $inv.BatteryMW = 0 }
    }
}
foreach ($pair in @(
    @('BatteryStaticData','DesignedCapacity','DesignMWh'),
    @('BatteryFullChargedCapacity','FullChargedCapacity','FullMWh'),
    @('BatteryCycleCount','CycleCount','Cycles')
)) {
    try {
        $record = Get-CimInstance -Namespace root/wmi -ClassName $pair[0] | Select-Object -First 1
        $value = $record.($pair[1])
        if ($null -ne $value -and $value -lt 1000000) { $inv[$pair[2]] = [int]$value }
    } catch {}
}
try {
    $report = [Windows.Devices.Power.Battery,Windows.Devices.Power,ContentType=WindowsRuntime]::AggregateBattery.GetReport()
    if (!$inv.DesignMWh) { $inv.DesignMWh = $report.DesignCapacityInMilliwattHours }
    if (!$inv.FullMWh) { $inv.FullMWh = $report.FullChargeCapacityInMilliwattHours }
    if ($null -eq $inv.BatteryMW) { $inv.BatteryMW = $report.ChargeRateInMilliwatts }
} catch {}
Check 'Boot' { $inv.Boot = (Get-CimInstance Win32_OperatingSystem).LastBootUpTime.ToUniversalTime().Ticks.ToString() }
Check 'Panel' {
    $connections = Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorConnectionParams
    # LVDS, embedded DisplayPort / UDI, INTERNAL (unsigned or signed).
    $inner = $connections | Where-Object { $_.Active -and $_.VideoOutputTechnology -in 6,11,13,2147483648,-2147483648 }
    $inv.Panel = if ($inner) { 'ok' } else { 'missing' }
}
Check 'Brightness' {
    $levels = Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness
    $active = @($levels | Where-Object Active)
    $inv.Brightness = if ($active.Count -eq 1) { 'ok' } else { 'missing' }
    if ($active.Count -eq 1) { $inv.Bright = [int]$active[0].CurrentBrightness }
}
Check 'Light' {
    $sensor = [Windows.Devices.Sensors.LightSensor,Windows.Devices.Sensors,ContentType=WindowsRuntime]::GetDefault()
    $inv.Light = if ($null -ne $sensor) { 'ok' } else { 'missing' }
    if ($null -ne $sensor) {
        try {
            $reading = $sensor.GetCurrentReading()
            if ($reading) { $inv.Lux = [double]$reading.IlluminanceInLux }
        } catch {}
    }
}
Check 'Temperature' {
    $zones = Get-CimInstance -Namespace root/wmi -ClassName MSAcpi_ThermalZoneTemperature
    $inv.Temperature = if ($zones) { 'ok' } else { 'missing' }
}
$inv | ConvertTo-Json -Compress -Depth 4
