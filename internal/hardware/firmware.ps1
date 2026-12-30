# Without explicit numeric parameters from Go, the probe only performs GET.
function FailureKind($failure) {
    switch -Regex ($failure.FullyQualifiedErrorId) {
        '80041003|80070005|UnauthorizedAccess' { return 'denied' }
        '80041010|8004100E|80041002' { return 'missing' }
        '80041069|80043001' { return 'timeout' }
    }
    if ($failure.CategoryInfo.Category -eq 'PermissionDenied') { return 'denied' }
    return 'error'
}

function Packet([int]$verb, [int]$command, [int]$value=0, [int]$sub=2) {
    $data = [byte[]]::new(32)
    $data[1] = $verb
    $data[3] = $command
    if ($command -eq 0x10) {
        $data[4] = $sub
        $data[6] = $value
    } else {
        $data[4] = $value
    }
    $out = Invoke-CimMethod -InputObject $mi -MethodName MiInterface -Arguments @{InData=$data}
    return ,([int[]]$out.OutData)
}

function Snapshot {
    $result.Mode = Packet 0xFA 8
    $result.Status = 'ok'
    $result.Limit = $null
    $result.LimitError = ''
    if ($result.Mode[1] -in 0x80,0xE0) {
        try { $result.Limit = Packet 0xFA 16 }
        catch { $result.LimitError = FailureKind $_ }
    }
}

function Current {
    if ($echoMode -eq 1) {
        if ($op -eq 8 -and $result.Mode.Length -gt 2 -and $result.Mode[1] -eq 8) { return $result.Mode[2] }
    } elseif ($op -eq 8) {
        if ($result.Mode.Length -gt 4 -and $result.Mode[1] -eq 0x80) { return $result.Mode[4] }
    } elseif ($null -ne $result.Limit -and $result.Limit.Length -gt 6 -and $result.Limit[1] -eq 0x80) {
        if ($result.Limit[6] -eq 4) { return 1 }
        return $result.Limit[6]
    }
    return -1
}

function ApplySetting {
    $value = Current
    if ($value -eq $want) { return 'same' }
    if ($value -ne $old) { return 'changed' }
    $reply = Packet 0xFB $op $want
    if ($reply[1] -eq 0xE0) { Snapshot; return 'rejected' }
    if (($echoMode -eq 1 -and $reply[1] -ne 8) -or
        ($echoMode -eq 0 -and $reply[1] -ne 0x80)) { Snapshot; return 'failed' }
    for ($i=0; $i -lt 5; $i++) {
        Start-Sleep -Milliseconds 120
        Snapshot
        if ((Current) -eq $want) { break }
    }
    return 'sent'
}

$result = @{Status='missing'}
try {
    $mi = Get-CimInstance -Namespace root/wmi -ClassName MiCommonInterface | Select-Object -First 1
    if ($null -ne $mi) {
        Snapshot
        if ($op -in 8,16) { $result.Outcome = ApplySetting }
        if ($sensors -and $result.Mode[1] -eq 0x80) {
            try { $result.Adapter = Packet 0xFA 16 0 6 } catch {}
            try { $result.Health = Packet 0xFA 16 0 1 } catch {}
        }
    }
} catch { $result.Status = FailureKind $_ }
$result | ConvertTo-Json -Compress
