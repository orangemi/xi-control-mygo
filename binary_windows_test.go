package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

// Exercise the shipped GUI executable without showing a window, registering
// an instance, publishing a release or changing a device. Never print reports.
func TestReleaseBinary(t *testing.T) {
	file := os.Getenv("XI_CHECK_EXE")
	if file == "" {
		t.Skip("set XI_CHECK_EXE to the Windows x64 build")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "出行测试 Xi Control.exe")
	if err = os.WriteFile(exe, data, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, ".portable"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, args ...string) ([]byte, error) {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), 35*time.Second)
		defer stop()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		return out, err
	}
	cases := []struct {
		scenario hw.Scenario
		mode     hw.State
	}{
		{hw.Classic, hw.OK}, {hw.Echo, hw.OK}, {hw.Absent, hw.Missing},
		{hw.Refusal, hw.Rejected}, {hw.Slow, hw.Timeout}, {hw.Live, ""},
	}
	for _, tc := range cases {
		t.Run(string(tc.scenario), func(t *testing.T) {
			raw, err := run(t, "--source", string(tc.scenario), "--report", "-")
			if err != nil {
				t.Fatal(err)
			}
			var r hw.Report
			if err = json.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			if r.Source != string(tc.scenario) || r.Time.IsZero() || r.Firmware.ModeState == "" {
				t.Fatal("incomplete report")
			}
			if tc.mode != "" && r.Firmware.ModeState != tc.mode {
				t.Fatal(r.Firmware.ModeState)
			}
			if tc.scenario == hw.Classic && (r.Firmware.Limit != 80 || !r.Touchpad.Haptic) {
				t.Fatal("classic capabilities")
			}
			if tc.scenario == hw.Echo && r.Firmware.LimitState == hw.OK {
				t.Fatal("echo accepted as a real limit")
			}
			for _, key := range []string{"Instance", "Boot", "SerialNumber", "Launch", "KeyCodes"} {
				if bytes.Contains(raw, []byte(`"`+key+`":`)) {
					t.Errorf("unexpected report field %s", key)
				}
			}
		})
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal("unexpected file beside the EXE during report export", err)
	}
	path := filepath.Join(dir, "模拟 report.json")
	if _, err = run(t, "--source", "classic", "--report", path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil || !json.Valid(before) {
		t.Fatal("report file invalid", err)
	}
	if _, err = run(t, "--source", "echo", "--report", path); err == nil {
		t.Fatal("overwrote existing report")
	}
	if after, e := os.ReadFile(path); e != nil || !bytes.Equal(before, after) {
		t.Fatal("report changed", e)
	}
	if _, err = run(t, "--source", "invalid", "--report", "-"); err == nil {
		t.Fatal("accepted invalid data source")
	}
}
