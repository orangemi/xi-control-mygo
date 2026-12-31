# Request data is JSON on stdin. The task and shortcut always run the app
# with fixed arguments as the logged-in user, at ordinary user privilege.
[Console]::InputEncoding = [Text.UTF8Encoding]::new($false)
$request = [Console]::ReadLine() | ConvertFrom-Json
$sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
if (!$sid -or $sid -ne $request.SID) { throw 'Desktop account mismatch' }
$exe = $request.Executable
$action = $request.Action
$marker = "XiControlMyGo/$sid"
$taskName = "XiControlMyGo-$sid"
$result = @{ Login=$false; Shortcut=$false; LoginConflict=$false; ShortcutConflict=$false; LoginFailed=$false; ShortcutFailed=$false }

function Get-LoginTask {
    try { return $folder.GetTask($taskName) }
    catch {
        if ($_.Exception.GetBaseException().HResult -eq -2147024894) { return $null }
        throw
    }
}
function New-LoginDefinition {
    $def = $scheduler.NewTask(0)
    $def.RegistrationInfo.Description = $marker
    $def.Principal.UserId = $sid
    $def.Principal.LogonType = 3 # Interactive token
    $def.Principal.RunLevel = 0
    $def.Settings.DisallowStartIfOnBatteries = $false
    $def.Settings.StopIfGoingOnBatteries = $false
    $def.Settings.ExecutionTimeLimit = 'PT0S'
    $def.Settings.MultipleInstances = 2 # Ignore new
    $login = $def.Triggers.Create(9)
    $login.UserId = $sid
    $login.Delay = 'PT10S'
    # Reconnect to a local or remote session.
    foreach ($change in 1,3) {
        $connect = $def.Triggers.Create(11)
        $connect.UserId = $sid
        $connect.StateChange = $change
        $connect.Delay = 'PT10S'
    }
    $run = $def.Actions.Create(0)
    $run.Path = $exe
    $run.Arguments = '--startup'
    return $def
}
function Sync-Login {
    $scheduler = New-Object -ComObject Schedule.Service
    $scheduler.Connect()
    $folder = $scheduler.GetFolder('\')
    $task = Get-LoginTask
    if ($task) {
        $def = $task.Definition
        $run = $def.Actions.Item(1)
        if ($def.RegistrationInfo.Description -ne $marker -or $def.Actions.Count -ne 1 -or
            $run.Arguments -ne '--startup' -or $def.Principal.RunLevel -ne 0) {
            $result.LoginConflict=$true
            return
        }
    }
    $repair = $action -eq 'repair' -and $task -and $task.Enabled -and $run.Path -ne $exe -and ![IO.File]::Exists($run.Path)
    if ($action -eq 'addLogin' -or $repair) {
        $mode = if ($task) {4} else {2}
        $null = $folder.RegisterTaskDefinition($taskName,(New-LoginDefinition),$mode,$sid,$null,3)
        $task = Get-LoginTask
    } elseif ($action -eq 'removeLogin' -and $task) {
        $folder.DeleteTask($taskName,0)
        $task = Get-LoginTask
    }
    $result.Login = [bool]($task -and $task.Enabled -and $task.Definition.Actions.Item(1).Path -eq $exe)
    if ($task -and $task.Enabled -and !$result.Login) { $result.LoginConflict=$true }
}

function Sync-Shortcut {
    $file = $request.Shortcut
    if (!$file) { throw 'Start menu not found' }
    $shell = New-Object -ComObject WScript.Shell
    $exists = [IO.File]::Exists($file)
    if ($exists) {
        $link = $shell.CreateShortcut($file)
        if ($link.Description -ne $marker -or $link.Arguments -ne '--settings') {
            $result.ShortcutConflict=$true
            return
        }
    }
    $repair = $action -eq 'repair' -and $exists -and $link.TargetPath -ne $exe -and ![IO.File]::Exists($link.TargetPath)
    if ($action -eq 'addShortcut' -or $repair) {
        $link = $shell.CreateShortcut($file)
        $link.TargetPath = $exe
        $link.Arguments = '--settings'
        $link.WorkingDirectory = [IO.Path]::GetDirectoryName($exe)
        $link.Description = $marker
        $link.Save()
    } elseif ($action -eq 'removeShortcut' -and $exists) {
        [IO.File]::Delete($file)
    }
    if ([IO.File]::Exists($file)) {
        $link = $shell.CreateShortcut($file)
        $result.Shortcut = ($link.TargetPath -eq $exe -and $link.Arguments -eq '--settings' -and $link.Description -eq $marker)
        $result.ShortcutConflict = !$result.Shortcut
    }
}
try { Sync-Login } catch { $result.LoginFailed=$true }
try { Sync-Shortcut } catch { $result.ShortcutFailed=$true }
$result | ConvertTo-Json -Compress
