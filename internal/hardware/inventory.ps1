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
    }
}
Check 'HID' {
    $devices = Get-CimInstance Win32_PnPEntity -Filter "PNPClass='HIDClass'"
    foreach ($d in $devices) {
        if ($d.Present -eq $false) { continue }
        $ids = @($d.HardwareID) + @($d.CompatibleID)
        foreach ($usage in @('0004','0005')) {
            if (!($ids -match "UP:000D_U:$usage$")) { continue }
            $kind = if ($usage -eq '0004') { 'touchscreen' } else { 'touchpad' }
            $virtual = $d.DeviceID -match '^(VHF|ROOT|SWD)\\|HID_DEVICE_SYSTEM_VHF'
            $inv.Devices += @{Kind=$kind; Virtual=$virtual; Problem=[int]$d.ConfigManagerErrorCode}
        }
    }
    $inv.HID = 'ok'
}
Check 'Panel' {
    $connections = Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorConnectionParams
    # LVDS, embedded DisplayPort / UDI, INTERNAL (unsigned or signed).
    $inner = $connections | Where-Object { $_.Active -and $_.VideoOutputTechnology -in 6,11,13,2147483648,-2147483648 }
    $inv.Panel = if ($inner) { 'ok' } else { 'missing' }
}
Check 'Brightness' {
    $levels = Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness
    $inv.Brightness = if ($levels | Where-Object Active) { 'ok' } else { 'missing' }
}
Check 'Light' {
    $sensor = [Windows.Devices.Sensors.LightSensor,Windows.Devices.Sensors,ContentType=WindowsRuntime]::GetDefault()
    $inv.Light = if ($null -ne $sensor) { 'ok' } else { 'missing' }
}
Check 'Temperature' {
    $zones = Get-CimInstance -Namespace root/wmi -ClassName MSAcpi_ThermalZoneTemperature
    $inv.Temperature = if ($zones) { 'ok' } else { 'missing' }
}
$inv | ConvertTo-Json -Compress -Depth 4
