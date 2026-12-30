# Local read-only meters. Each provider can fail independently.
$owner=[Diagnostics.Process]::GetProcessById($ownerId)
$provider=$null
foreach ($name in 'LibreHardwareMonitor','OpenHardwareMonitor') {
    try {
        $null=Get-CimClass -Namespace "root/$name" -ClassName Sensor
        $provider="root/$name"
        break
    } catch {}
}

# Multiple processes can submit work to the same physical engine. Add
# their utilization for that engine, then report the busiest engine.
function Get-Engines($m) {
    $engines=@{}
    foreach ($e in Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine -Property Name,UtilizationPercentage) {
        if ($null -eq $e.UtilizationPercentage) {continue}
        $id=$e.Name -replace '^pid_\d+_', ''
        $engines[$id]+=[double]$e.UtilizationPercentage
    }
    foreach ($id in $engines.Keys) {
        $key=if ($id -match 'engtype_(NPU|Neural)') {'NPU'} else {'GPU'}
        $m[$key]=[Math]::Min(100.0,[Math]::Max([double]$m[$key],[double]$engines[$id]))
    }
}
function Get-OptionalSensors($m) {
    if (!$provider) {return}
    foreach ($s in Get-CimInstance -Namespace $provider -ClassName Sensor) {
        if ($null -eq $s.Value) {continue}
        $v=[double]$s.Value
        switch ($s.SensorType) {
            'Temperature' { $m.Temperatures["$($s.Name) · $($s.Identifier)"]=$v }
            'Power' {
                if ($s.Name -eq 'CPU Package') {$m.CPUWatts=$v}
                if ($s.Name -in 'GPU Package','GPU Power','GPU Total Board Power','GPU Board Power') {$m.GPUWatts=$v}
            }
            'Clock' {if ($s.Name -eq 'GPU Core') {$m.GPUMHz=$v}}
            'Load' {if ($s.Name -match '^NPU( Core)?$') {$m.NPU=$v}}
        }
    }
}
while (!$owner.HasExited) {
    $timer=[Diagnostics.Stopwatch]::StartNew()
    $m=@{Temperatures=@{}}
    try {
        $cpu=Get-CimInstance Win32_PerfFormattedData_Counters_ProcessorInformation -Filter "Name='_Total'"
        $m.CPU=$cpu.PercentProcessorTime
        $m.CPUMHz=$cpu.ProcessorFrequency
    } catch {}
    try {
        $ram=Get-CimInstance Win32_OperatingSystem -Property TotalVisibleMemorySize,FreePhysicalMemory
        if ($ram.TotalVisibleMemorySize -gt 0 -and $null -ne $ram.FreePhysicalMemory) {
            $m.Memory=100*(1.0-$ram.FreePhysicalMemory/[double]$ram.TotalVisibleMemorySize)
        }
    } catch {}
    try {
        $battery=[Windows.Devices.Power.Battery,Windows.Devices.Power,ContentType=WindowsRuntime]::AggregateBattery.GetReport()
        if ($null -ne $battery.ChargeRateInMilliwatts) { $m.BatteryWatts=$battery.ChargeRateInMilliwatts/1000.0 }
    } catch {}
    try { Get-Engines $m } catch {}
    try {
        foreach ($z in Get-CimInstance -Namespace root/wmi -ClassName MSAcpi_ThermalZoneTemperature) {
            if ($z.CurrentTemperature -gt 0) {$m.Temperatures[$z.InstanceName]=($z.CurrentTemperature-2731.5)/10}
        }
    } catch {}
    try { Get-OptionalSensors $m } catch {}
    [Console]::WriteLine(($m | ConvertTo-Json -Depth 3 -Compress))
    $remaining=[Math]::Max(100,[int]($interval*1000-$timer.ElapsedMilliseconds))
    if ($owner.WaitForExit($remaining)) {break}
}
