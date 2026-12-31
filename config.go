package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

type ownership struct {
	Instance, Boot string
	Persistent     bool
}
type touchPref struct {
	KeepOff, Hidden bool
	Owned           ownership
}
type settings struct {
	Language language
	Gestures padSettings
	Curtain  curtainSettings
	Meters   meterPreferences
	OSD      osdSettings
	KeyCodes keyCodes
	Launch   [keyCount]hw.LaunchTarget
	Bindings [keyCount]string
	automation
	Threshold int
	// Zero leaves the existing firmware policy alone until the user chooses one.
	Target           int
	Screen, Pad      touchPref
	Hidden           [2]uint8 // battery, AC
	Rejected         [2]uint8
	BIOS, Board      string
	Theme            string
	HoldMS, DoubleMS int
	OSDMS            int
	MiDisabled       bool
}

func defaults() settings {
	return settings{Language: chinese, Gestures: defaultPadSettings(), Curtain: curtainSettings{MM: 12}, OSD: osdSettings{Position: 7, Opacity: 95, Fade: true}, Meters: defaultMeters(), Bindings: defaultBindings(), automation: newAutomation(), Threshold: 80, HoldMS: 400, DoubleMS: 300, OSDMS: 2800, Theme: "深色"}
}
func (c *settings) touch(kind string) *touchPref {
	if kind == "touchscreen" {
		return &c.Screen
	}
	return &c.Pad
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "XiControlMyGo", "settings.json"), nil
}
func loadSettings() (settings, error) {
	c := defaults()
	path, err := configPath()
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	if c.Language != englishUS {
		c.Language = chinese
	}
	// The first M3 build saved six bindings.
	if c.Bindings[copilotKey] == "" {
		c.Bindings[copilotKey] = "无动作"
	}
	if err != nil || !c.Gestures.valid() || !c.Curtain.valid() || !c.OSD.valid() || !c.automation.valid() || !c.Meters.valid() || !validBindings(c.Bindings) || !slices.Contains(hw.Thresholds, c.Threshold) ||
		(c.Target != 0 && c.Target != 100 && c.Target != c.Threshold) ||
		c.HoldMS < 0 || c.HoldMS > 2000 || c.DoubleMS < 0 || c.DoubleMS > 1000 || c.OSDMS < 500 || c.OSDMS > 10000 {
		return defaults(), fmt.Errorf("配置损坏，已停用写入")
	}
	return c, nil
}

func saveSettings(c settings) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func supply(r *hw.Report) int {
	if r != nil && r.Online != nil && *r.Online {
		return 1
	}
	return 0
}
func bit(mode string) uint8 {
	i := slices.Index(hw.Modes, mode)
	if i < 0 {
		return 0
	}
	return 1 << i
}
func (c *settings) identify(r *hw.Report) {
	if r.BIOS == "" || r.Board == "" {
		return
	}
	if c.Board != "" && r.Board != c.Board {
		c.Target = 0
		c.Traveling = false
		c.LastMode = ""
		c.Changes = [2]overlayChange{}
		c.Lid = lidChange{}
		c.Screen.Owned = ownership{}
		c.Pad.Owned = ownership{}
	}
	if c.BIOS != r.BIOS || c.Board != r.Board {
		c.Rejected = [2]uint8{}
		c.ChargeRejected = false
	}
	c.Board, c.BIOS = r.Board, r.BIOS
}
func (c settings) visible(r *hw.Report, src int) []string {
	modes := hw.Modes
	// The two simulation profiles have known capabilities. Never infer
	// support for a real laptop by writing trial modes.
	switch hw.Scenario(r.Source) {
	case hw.Classic:
		modes = []string{"节能", "静音", "智能", "高性能", "全速"}
	case hw.Echo:
		modes = []string{"静音", "均衡"}
	}
	var available, shown []string
	for _, m := range modes {
		b := bit(m)
		if c.Rejected[0]&c.Rejected[1]&b != 0 {
			continue
		}
		available = append(available, m)
		if c.Hidden[src]&b == 0 {
			shown = append(shown, m)
		}
	}
	if len(shown) < 2 {
		return available
	}
	return shown
}

func (c *settings) toggleMode(r *hw.Report, mode string, src int) bool {
	b := bit(mode)
	if c.Rejected[0]&c.Rejected[1]&b != 0 {
		return false
	}
	shown := c.visible(r, src)
	if slices.Contains(shown, mode) {
		if len(shown) <= 2 {
			return false
		}
		// Normalize after a BIOS change or an automatic rejection.
		c.Hidden[src] = 0
		for _, m := range hw.Modes {
			if !slices.Contains(shown, m) && c.Rejected[0]&c.Rejected[1]&bit(m) == 0 {
				c.Hidden[src] |= bit(m)
			}
		}
		c.Hidden[src] |= b
	} else {
		c.Hidden[src] &= ^b
	}
	return true
}

type gesture struct {
	down, held  bool
	click, hold *time.Timer
	generation  int
}

func (g *gesture) reset() {
	if g.click != nil {
		g.click.Stop()
	}
	if g.hold != nil {
		g.hold.Stop()
	}
	*g = gesture{generation: g.generation + 1}
}

// Called only on the UI thread, including timer callbacks. Invalidate
// queued callbacks too when a source changes or the watcher reconnects.
func (g *gesture) input(down bool, c settings, post func(func()), run func(int)) {
	if g.down == down {
		return
	}
	g.down = down
	if down {
		if g.click != nil {
			g.click.Stop()
			g.generation++
		}
		if c.HoldMS > 0 {
			id := g.generation
			g.hold = time.AfterFunc(time.Duration(c.HoldMS)*time.Millisecond, func() {
				post(func() {
					if g.generation != id || !g.down {
						return
					}
					g.held = true
					run(miHold)
				})
			})
		}
		return
	}
	if g.hold != nil {
		g.hold.Stop()
		g.hold = nil
	}
	if g.held {
		g.reset()
		return
	}
	if g.click != nil {
		g.reset()
		run(miDouble)
		return
	}
	if c.DoubleMS == 0 {
		g.reset()
		run(miTap)
		return
	}
	g.generation++
	id := g.generation
	g.click = time.AfterFunc(time.Duration(c.DoubleMS)*time.Millisecond, func() {
		post(func() {
			if g.generation != id {
				return
			}
			g.click = nil
			run(miTap)
		})
	})
}

func (c settings) showDevice(r *hw.Report, kind string) bool {
	_, state := r.PhysicalIndex(kind)
	return !c.touch(kind).Hidden && state != hw.Missing
}
