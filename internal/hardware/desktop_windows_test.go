package hardware

import (
	"context"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise Windows' real shortcut implementation in a disposable directory.
// Construct a task definition in memory, but never register or delete a task.
func TestDesktopIntegration(t *testing.T) {
	if os.Getenv("XI_TEST_DESKTOP") != "yes" {
		t.Skip("interactive desktop only")
	}
	user, err := InteractiveProfile()
	if err != nil || user.DifferentUser || user.Programs == "" || user.Roaming == "" || user.SID == "" {
		t.Fatalf("interactive profile: %v", err)
	}
	t.Log("desktop account and roaming folder resolved")
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	exe, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "移动 test tool.exe")
	req := desktopRequest{Inspect, user.SID, target, filepath.Join(dir, "测试 link.lnk")}
	script, _, ok := strings.Cut(desktopScript, "try { Sync-Login }")
	if !ok {
		t.Fatal("missing script entry point")
	}
	script += `
 $scheduler = New-Object -ComObject Schedule.Service
 $scheduler.Connect()
 $def=New-LoginDefinition
 if($def.Triggers.Count -ne 3 -or $def.Settings.DisallowStartIfOnBatteries -or $def.Settings.StopIfGoingOnBatteries -or $def.Actions.Item(1).Arguments -ne '--startup' -or $def.Principal.RunLevel -ne 0){throw 'bad login task'}
 Sync-Shortcut
 $result|ConvertTo-Json -Compress
 `
	check := func(action DesktopAction, want, conflict bool) {
		t.Helper()
		req.Action = action
		state, err := runDesktop(ctx, req, script)
		if err != nil || state.Shortcut != want || state.ShortcutConflict != conflict {
			t.Fatalf("%s %+v %v", action, state, err)
		}
	}
	state, err := runDesktop(ctx, req, desktopScript)
	if err != nil || state.LoginFailed || state.ShortcutFailed {
		t.Fatal("inspect", state, err)
	}
	check(AddShortcut, true, false)
	check(Inspect, true, false)
	req.Executable = filepath.Join(exe, "notepad.exe")
	check(Repair, true, false)
	check(RemoveShortcut, false, false)
	if err := os.WriteFile(req.Shortcut, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	req.Action = RemoveShortcut
	state, err = runDesktop(ctx, req, desktopScript)
	if err != nil || !state.ShortcutConflict && !state.ShortcutFailed {
		t.Fatal(state, err)
	}
	if b, err := os.ReadFile(req.Shortcut); err != nil || string(b) != "foreign" {
		t.Fatal("overwrote foreign shortcut")
	}
}
