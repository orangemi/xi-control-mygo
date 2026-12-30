package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func demo(t *testing.T, sc hw.Scenario) *panel {
	t.Helper()
	p := newPanel()
	p.source.Set(sc)
	r := hw.NewReader(sc).Read(t.Context())
	p.report.Set(&r)
	return p
}

func TestPreview(t *testing.T) {
	p := demo(t, hw.Classic)
	original := p.report.Peek()
	var copied string
	p.copyText = func(s string) { copied = s }
	tt := ui.NewTester(p.view, width, height)
	tt.Focus("智能")
	tt.Key(0, ui.KeyRight)
	if !tt.Focused("高性能") {
		t.Fatal("cannot reach next performance mode")
	}
	for _, item := range []string{"高性能", "充满", "触摸屏", "硬件报告", "复制 JSON 报告"} {
		if err := tt.Click(item); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	if !json.Valid([]byte(copied)) || !tt.HasText("高性能") || !tt.HasText("100%") || !tt.HasText("已禁用") {
		t.Fatal(tt.Texts())
	}
	if original.DeviceStatus("touchscreen") != "已开启" || original.Firmware.Mode != "智能" {
		t.Fatal("preview changed original")
	}
	tt.Key(0, ui.KeyEscape)
	if !tt.HasText("快速设置") {
		t.Error(tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Error(u)
	}
}

func TestReadOnlyAndRejected(t *testing.T) {
	for _, sc := range []hw.Scenario{hw.Live, hw.Refusal, hw.Absent} {
		fixture := sc
		if sc == hw.Live {
			fixture = hw.Classic
		}
		p := demo(t, fixture)
		p.source.Set(sc)
		r := p.report.Peek()
		r.Source = string(sc)
		if sc == hw.Live {
			r.Firmware = hw.Firmware{ModeState: hw.OK, Mode: "静音", LimitState: hw.OK, Limit: 80}
		}
		for _, action := range []string{"节能", "充满"} {
			p.dispatch(action)
		}
		if sc == hw.Live {
			p.dispatch("touchpad")
		}
		if p.report.Peek() != r {
			t.Fatal("changed", sc)
		}
	}
}

func TestSupersededRead(t *testing.T) {
	p := newPanel()
	defer p.stop()
	calls := make(chan func(), 2)
	p.post = func(fn func()) { calls <- fn }
	take := func() func() {
		select {
		case fn := <-calls:
			return fn
		case <-time.After(2 * time.Second):
			t.Fatal("no update")
			return nil
		}
	}
	p.scan(hw.Classic)
	stale := take()
	p.scan(hw.Echo)
	take()()
	stale()
	if p.report.Peek().Firmware.Dialect != "Echo" {
		t.Fatal("superseded report published")
	}
}

func TestReportFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := export(path, hw.Classic); err != nil {
		t.Fatal(err)
	}
	if err := export(path, hw.Absent); !os.IsExist(err) {
		t.Fatal("must not overwrite", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !json.Valid(data) {
		t.Fatal(err)
	}
}

func TestRender(t *testing.T) {
	if _, err := png.Decode(bytes.NewReader(trayIcon())); err != nil {
		t.Fatal(err)
	}
	p := demo(t, hw.Classic)
	for _, item := range []string{"panel", "report", "light"} {
		p.details.Set(item == "report")
		p.light.Set(item == "light")
		tt := ui.NewTester(p.view, width, height)
		if img := tt.Image(); img.RGBAAt(0, 0).A != 0 {
			t.Fatal("opaque corners")
		}
		for _, label := range []string{"收起到托盘", "本机", "超时", "Classic"} {
			b, ok := tt.Find(label)
			if !ok || b.X < 0 || b.Y < 0 || b.X+b.W > width || b.Y+b.H > height {
				t.Errorf("%s: %+v", label, b)
			}
		}
		if dir := os.Getenv("XI_PREVIEW_DIR"); dir != "" {
			f, err := os.Create(filepath.Join(dir, item+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, ui.Render(p.view, width, height, 2)); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
