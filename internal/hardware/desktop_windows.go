package hardware

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Resolve the shell account independently of the elevated process. Never
// register a task or shortcut for the account used to answer a UAC prompt.
func InteractiveProfile() (DesktopUser, error) {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.GetShellWindow(), &pid); err != nil || pid == 0 {
		return DesktopUser{}, ErrAccess
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return DesktopUser{}, err
	}
	defer windows.CloseHandle(proc)
	var token windows.Token
	if err = windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
		return DesktopUser{}, err
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	if err != nil {
		return DesktopUser{}, err
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return DesktopUser{}, err
	}
	user := DesktopUser{SID: owner.User.Sid.String(), DifferentUser: !self.User.Sid.Equals(owner.User.Sid)}
	// Administrator Protection can use a separate elevation identity.
	// A linked non-elevated token must still match the actual shell.
	var folders windows.Token
	if user.DifferentUser {
		linked, e := windows.GetCurrentProcessToken().GetLinkedToken()
		if e != nil {
			return user, ErrAccess
		}
		defer linked.Close()
		account, e := linked.GetTokenUser()
		if e != nil || linked.IsElevated() || !account.User.Sid.Equals(owner.User.Sid) {
			return user, ErrAccess
		}
		folders = linked
		user.DifferentUser = false
	}
	user.Roaming, err = folders.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return user, err
	}
	// A missing Start menu must not disable the hardware controller.
	user.Programs, _ = folders.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if key, e := registry.OpenKey(registry.USERS, user.SID+`\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); e == nil {
		defer key.Close()
		if v, _, e := key.GetIntegerValue("AppsUseLightTheme"); e == nil {
			light := v != 0
			user.Light = &light
		}
	}
	return user, nil
}

//go:embed desktop.ps1
var desktopScript string

type desktopRequest struct {
	Action                    DesktopAction
	SID, Executable, Shortcut string
}

func ApplyDesktop(ctx context.Context, user DesktopUser, action DesktopAction) (DesktopState, error) {
	exe, err := os.Executable()
	if err != nil {
		return DesktopState{}, err
	}
	if user.DifferentUser || user.SID == "" {
		return DesktopState{}, ErrAccess
	}
	req := desktopRequest{Action: action, SID: user.SID, Executable: exe}
	if user.Programs != "" {
		req.Shortcut = filepath.Join(user.Programs, "Xi Control MyGo.lnk")
	}
	return runDesktop(ctx, req, desktopScript)
}

func runDesktop(ctx context.Context, req desktopRequest, script string) (DesktopState, error) {
	cmd, err := powershell(ctx, script)
	if err != nil {
		return DesktopState{}, err
	}
	if Elevated() {
		token, e := windows.GetCurrentProcessToken().GetLinkedToken()
		if e != nil {
			return DesktopState{}, e
		}
		defer token.Close()
		if token.IsElevated() {
			return DesktopState{}, ErrAccess
		}
		cmd.Env, err = token.Environ(false)
		if err != nil {
			return DesktopState{}, err
		}
		cmd.SysProcAttr.Token = syscall.Token(token)
	}
	data, err := json.Marshal(req)
	if err != nil {
		return DesktopState{}, err
	}
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		return DesktopState{}, err
	}
	var state DesktopState
	err = json.Unmarshal(out, &state)
	return state, err
}
