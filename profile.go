package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Resolve once per live session. Recovery records must go back to the
// same location even if a marker is added or removed while running.
type profile struct {
	Path                         string
	Portable, Fallback, Migrated bool
}

func selectProfile(roaming, dir string) profile {
	var user profile
	if roaming != "" {
		user.Path = filepath.Join(roaming, "XiControlMyGo", "settings.json")
	}
	if dir == "" {
		return user
	}
	local := filepath.Join(dir, "settings.json")
	requested := false
	for _, name := range []string{".portable", "portable.txt", "settings.json"} {
		if f, err := os.Lstat(filepath.Join(dir, name)); err == nil && f.Mode().IsRegular() {
			requested = true
			break
		}
	}
	if !requested {
		return user
	}
	fallback := user
	fallback.Fallback = true
	// Check both the directory (atomic saves) and an existing settings file.
	probe, err := os.CreateTemp(dir, ".xi-write-*")
	if err != nil {
		return fallback
	}
	probe.Close()
	if os.Remove(probe.Name()) != nil {
		return fallback
	}
	portable := profile{Path: local, Portable: true}
	f, err := os.Lstat(local)
	if err == nil {
		// A downloaded EXE may be next to another program's settings.json.
		// Only recognize the shape of a Xi Control MyGo settings file.
		if !f.Mode().IsRegular() || f.Mode().Perm()&0222 == 0 {
			return fallback
		}
		data, e := os.ReadFile(local)
		var shape struct {
			Threshold *int
			Bindings  []string
		}
		if e != nil || json.Unmarshal(data, &shape) != nil || shape.Threshold == nil || len(shape.Bindings) == 0 {
			return fallback
		}
		h, e := os.OpenFile(local, os.O_WRONLY, 0)
		if e != nil {
			return fallback
		}
		h.Close()
		return portable
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fallback
	}
	if user.Path == "" {
		return portable
	}
	// The user's profile remains intact. Never replace a neighbouring file
	// created between the existence check and the migration.
	data, err := os.ReadFile(user.Path)
	if errors.Is(err, os.ErrNotExist) {
		return portable
	}
	if err != nil {
		return fallback
	}
	dst, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fallback
	}
	_, err = dst.Write(data)
	if err == nil {
		err = dst.Sync()
	}
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(local)
		return fallback
	}
	portable.Migrated = true
	return portable
}

func (p profile) logPath() string {
	if p.Path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p.Path), "xi-control-mygo.log")
}

// Log only fixed event names and counts. Never record free-form errors,
// arguments, device IDs, account information or report contents.
type diagnosticEvent string

const logEnabled diagnosticEvent = "logging-enabled"

const (
	logStart        diagnosticEvent = "start"
	logStop         diagnosticEvent = "stop"
	logScan         diagnosticEvent = "scan"
	logFailure      diagnosticEvent = "operation-failed"
	logShell        diagnosticEvent = "desktop-integration"
	logShellFailure diagnosticEvent = "desktop-integration-failed"
	logFallback     diagnosticEvent = "portable-unavailable"
)
const maxLogSize = 512 * 1024

func (p profile) appendEvent(event diagnosticEvent, count int) error {
	path := p.logPath()
	if path == "" {
		return os.ErrPermission
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return os.ErrPermission
		}
		if info.Size() >= maxLogSize {
			if err := os.Rename(path, path+".1"); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s %s %d\n", time.Now().UTC().Format(time.RFC3339), event, count)
	return errors.Join(err, f.Close())
}
