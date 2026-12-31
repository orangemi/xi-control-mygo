package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func TestPortableMigration(t *testing.T) {
	for _, marker := range []string{".portable", "portable.txt"} {
		t.Run(marker, func(t *testing.T) {
			roaming, dir := t.TempDir(), t.TempDir()
			base := selectProfile(roaming, dir)
			if base.Portable || base.Path != filepath.Join(roaming, "XiControlMyGo", "settings.json") {
				t.Fatal(base)
			}
			c := defaults()
			c.Language = englishUS
			c.Threshold = 60
			c.Screen.Owned = ownership{"device", "boot", true}
			if err := base.save(c); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, marker)
			if err := os.WriteFile(file, nil, 0600); err != nil {
				t.Fatal(err)
			}
			local := selectProfile(roaming, dir)
			if !local.Portable || !local.Migrated || local.Path != filepath.Join(dir, "settings.json") {
				t.Fatal(local)
			}
			if got, err := local.load(); err != nil || got != c {
				t.Fatal(err, got.Language)
			}
			if err := local.save(defaults()); err != nil {
				t.Fatal(err)
			}
			if got, err := base.load(); err != nil || got != c {
				t.Fatal("original profile changed", err)
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			existing := selectProfile(roaming, dir)
			if !existing.Portable || existing.Migrated {
				t.Fatal(existing)
			}
			if got, err := existing.load(); err != nil || got != defaults() {
				t.Fatal(err)
			}
			if err := os.Chmod(local.Path, 0400); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(local.Path, 0600)
			if p := selectProfile(roaming, dir); !p.Fallback || p.Path != base.Path {
				t.Fatal(p)
			}
		})
	}
}
func TestForeignSettings(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "settings.json")
	data := []byte(`{"project":"other"}`)
	if err := os.WriteFile(f, data, 0600); err != nil {
		t.Fatal(err)
	}
	p := selectProfile(t.TempDir(), dir)
	if p.Portable || p.Path == f {
		t.Fatal(p)
	}
	if err := p.save(defaults()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(f); err != nil || !bytes.Equal(got, data) {
		t.Fatal("overwrote unrelated settings", err)
	}
}
func TestDiagnostics(t *testing.T) {
	a := newPanel()
	a.system.store = selectProfile(t.TempDir(), "")
	a.live.SoundFile = "C:/private/path.wav"
	a.live.Launch[miTap].Arguments = "secret"
	a.live.Screen.Owned.Instance = "device-ID"
	path := a.system.store.logPath()
	a.diagnose(logScan, 2)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("log enabled by default")
	}
	a.live.Diagnostics = true
	a.diagnose(logScan, 2)
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasSuffix(string(data), " scan 2\n") || len(strings.Fields(string(data))) != 3 {
		t.Fatal("unexpected log record", err)
	}
	if err = os.WriteFile(path, make([]byte, maxLogSize), 0600); err != nil {
		t.Fatal(err)
	}
	a.diagnose(logStop, 0)
	if info, err := os.Stat(path + ".1"); err != nil || info.Size() != maxLogSize {
		t.Fatal("log not rotated", err)
	}
	a.source.Set(hw.Classic)
	a.diagnose(logFailure, 1)
	after, err := os.ReadFile(path)
	if err != nil || !strings.HasSuffix(string(after), " stop 0\n") {
		t.Fatal("demo wrote log", err)
	}
}
func TestDesktopOptions(t *testing.T) {
	a := demo(t, hw.Classic)
	tt := ui.NewTester(a.settingsView, settingsWidth, settingsHeight)
	for _, label := range []string{"登录启动", "开始菜单", "记录日志", "查看关于", "发布页面"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err, tt.Texts())
		}
	}
	state := a.system.state.Peek()
	if !state.Login || !state.Shortcut || !a.cfg.Peek().Diagnostics || a.live != defaults() || a.system.store.Path != "" || !strings.Contains(a.message.Peek(), "/releases") {
		t.Fatal("invalid demo state", state)
	}
	if !confirmed(state, hw.AddLogin) || confirmed(state, hw.RemoveShortcut) || confirmed(hw.DesktopState{LoginConflict: true}, hw.RemoveLogin) || confirmed(hw.DesktopState{ShortcutFailed: true}, hw.RemoveShortcut) {
		t.Fatal("unconfirmed operation accepted")
	}
	var opened int
	a.openSettings = func() { opened++ }
	for _, args := range [][]string{nil, {"--settings"}, {"--source", "live"}, {"--startup"}} {
		a.forward(args, func(bool) { t.Fatal("unexpected panel") })
	}
	if opened != 3 || a.source.Peek() != hw.Classic {
		t.Fatal(opened)
	}
}
