# M0 allows exactly two GET requests. Never send a mode or threshold value.
function FailureKind($failure) {
    switch -Regex ($failure.FullyQualifiedErrorId) {
        '80041003|80070005|UnauthorizedAccess' { return 'denied' }
        '80041010|8004100E|80041002' { return 'missing' }
        '80041069|80043001' { return 'timeout' }
    }
    if ($failure.CategoryInfo.Category -eq 'PermissionDenied') { return 'denied' }
    return 'error'
}

$result = @{Status='missing'}
try {
    $mi = Get-CimInstance -Namespace root/wmi -ClassName MiCommonInterface | Select-Object -First 1
    if ($null -ne $mi) {
        $data = [byte[]]::new(32)
        $data[1] = 0xFA
        $data[3] = 0x08
        $mode = Invoke-CimMethod -InputObject $mi -MethodName MiInterface -Arguments @{InData=$data}
        $result.Mode = [int[]]$mode.OutData
        $result.Status = 'ok'
        if ($result.Mode[1] -in 0x80,0xE0) {
            try {
                $data[3] = 0x10
                $data[4] = 0x02
                $limit = Invoke-CimMethod -InputObject $mi -MethodName MiInterface -Arguments @{InData=$data}
                $result.Limit = [int[]]$limit.OutData
            } catch { $result.LimitError = FailureKind $_ }
        }
    }
} catch { $result.Status = FailureKind $_ }
$result | ConvertTo-Json -Compress
