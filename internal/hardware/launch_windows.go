package hardware

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// Launch only as the interactive user, never with the hardware controller's
// administrator privileges. Input is JSON on stdin, not PowerShell code.
func Launch(ctx context.Context, t LaunchTarget) error {
	token, err := windows.GetCurrentProcessToken().GetLinkedToken()
	if err != nil {
		return err
	}
	defer token.Close()
	if token.IsElevated() {
		return ErrAccess
	}
	var pid uint32
	if _, err = windows.GetWindowThreadProcessId(windows.GetShellWindow(), &pid); err != nil {
		return err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	var shell windows.Token
	if err = windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &shell); err != nil {
		return err
	}
	defer shell.Close()
	owner, err := shell.GetTokenUser()
	if err != nil {
		return err
	}
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !user.User.Sid.Equals(owner.User.Sid) {
		return errors.New("当前桌面用户不匹配")
	}
	cmd, err := powershell(ctx, launchScript+launchStart)
	if err != nil {
		return err
	}
	cmd.Env, err = token.Environ(false)
	if err != nil {
		return err
	}
	cmd.SysProcAttr.Token = syscall.Token(token)
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}

const launchScript = `
[Console]::InputEncoding=[Text.UTF8Encoding]::new($false)
$target=([Console]::In.ReadToEnd() | ConvertFrom-Json)
$info=[Diagnostics.ProcessStartInfo]::new()
$info.UseShellExecute=$true
$info.FileName=[Environment]::ExpandEnvironmentVariables($target.Path)
$info.Arguments=[Environment]::ExpandEnvironmentVariables($target.Arguments)
if ($info.FileName -notmatch '^https?://') {
    if (![IO.Path]::IsPathRooted($info.FileName) -or ![IO.File]::Exists($info.FileName)) {throw 'Expected a file'}
    $info.WorkingDirectory=[IO.Path]::GetDirectoryName($info.FileName)
}
`
const launchStart = `$null=[Diagnostics.Process]::Start($info)
`
