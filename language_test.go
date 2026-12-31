package main

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

func checkEnglish(t *testing.T, page string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	for _, v := range tt.Texts() {
		if v != "简体中文" && strings.IndexFunc(v, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			t.Errorf("%s not translated: %q", page, v)
		}
	}
}

func TestPanelScenarios(t *testing.T) {
	for _, sc := range []hw.Scenario{hw.Classic, hw.Echo, hw.Absent, hw.Refusal, hw.Slow} {
		t.Run(string(sc), func(t *testing.T) {
			a := demo(t, sc)
			for _, lang := range []language{chinese, englishUS} {
				for _, theme := range []string{"浅色", "深色"} {
					t.Run(string(lang)+"/"+theme, func(t *testing.T) {
						a.configure(func(c *settings) { c.Language = lang; c.Theme = theme })
						if a.light.Peek() != (theme == "浅色") {
							t.Fatal("theme not applied")
						}
						tt := ui.NewTester(a.view, width, height)
						for _, page := range []string{"快速设置", "硬件报告"} {
							a.details.Set(page == "硬件报告")
							tt.Frame()
							if !tt.HasText(lang.tr(page)) {
								t.Fatal("missing title", tt.Texts())
							}
							if lang == englishUS {
								checkEnglish(t, page, tt)
							}
							for _, label := range []string{"收起到托盘", "本机", "超时", "Classic"} {
								b, ok := tt.Find(lang.tr(label))
								if !ok || b.X < 0 || b.Y < 0 || b.X+b.W > width || b.Y+b.H > height {
									t.Errorf("%s %s: %+v", page, label, b)
								}
							}
						}
					})
				}
			}
		})
	}
}

func TestLanguages(t *testing.T) {
	a := demo(t, hw.Classic)
	tt := ui.NewTester(a.settingsView, settingsWidth, settingsHeight)
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	if a.lang.Peek() != englishUS || a.live != defaults() {
		t.Fatal("language selection leaked into live config")
	}

	for _, page := range []string{"常规", "功能", "电池", "屏幕", "曲线", "触控板", "性能", "按键", "提示", "监控", "关于"} {
		a.page.Set(page)
		checkEnglish(t, page, tt)
		if page == "触控板" {
			for _, tab := range []string{"滑动", "按压"} {
				a.pad.tab.Set(tab)
				checkEnglish(t, tab, tt)
			}
		}
	}
	main := ui.NewTester(a.view, width, height)
	checkEnglish(t, "panel", main)
	a.details.Set(true)
	checkEnglish(t, "report", main)
	for i := range 3 {
		a.configure(func(c *settings) { c.Meters.Layout = i })
		w, h := dimensions(i)
		checkEnglish(t, "monitor", ui.NewTester(a.monitor.view, float32(w), float32(h)))
	}
	if a.item("保持唤醒", func() {}).Label != "Stay awake" || a.lang.Peek().tr("模拟 · 亮度 · 65%") != "Demo · Brightness · 65%" {
		t.Fatal("tray or overlay")
	}
	a.page.Set("常规")
	tt.Frame()
	if err := tt.Click("简体中文"); err != nil || !tt.HasText("常规") {
		t.Fatal(err, tt.Texts())
	}
}
func TestActionVisibility(t *testing.T) {
	c := defaults()
	c.Bindings[miTap] = "触控板"
	c.HideAwake, c.HideRate, c.Pad.Hidden, c.Screen.Hidden = true, true, true, true
	for _, name := range []string{"触摸屏", "触控板", "保持唤醒", "循环刷新率"} {
		if slices.Contains(c.availableActions(), name) || c.activeAction(name) != "无动作" {
			t.Fatal(name)
		}
	}
	c.Pad.Hidden = false
	if c.activeAction(c.Bindings[miTap]) != "触控板" || !slices.Contains(c.availableActions(), "自动亮度") || len(actions) != 22 {
		t.Fatal(c.availableActions())
	}
}
func TestChargerBadge(t *testing.T) {
	r := hw.NewReader(hw.Classic).Read(t.Context())
	r.Firmware.AdapterKnown = true
	for _, v := range []struct {
		w    int
		want string
	}{{0, "?"}, {45, "!"}, {60, ""}, {100, ""}} {
		r.Firmware.AdapterWatts = v.w
		if got := chargerBadge(&r, 60); got != v.want {
			t.Fatal(v, got)
		}
	}
	r.Firmware.AdapterWatts = 45
	if chargerBadge(&r, 0) != "" {
		t.Fatal("warning threshold disabled")
	}
	*r.Online = false
	if chargerBadge(&r, 60) != "" || !strings.Contains(powerStatus(&r, true), "%") {
		t.Fatal("offline")
	}
}
