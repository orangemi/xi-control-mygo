package main

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const projectURL = "https://github.com/orangemi/xi-control-mygo"

func (a *panel) systemOptions(p palette, c settings, line func(string, func()), option func(string, string, bool, func())) {
	state := a.system.state.Get()
	working := a.system.working.Get()
	entry := func(label string, on, conflict, failed bool, enable, disable hw.DesktopAction) {
		switch {
		case working:
			ui.Text(p.tr("核对中")).Style(s.TextColor(p.dim))
		case conflict:
			ui.Text(p.tr(label) + " · " + p.tr("名称冲突")).Style(s.TextColor(p.dim))
		case failed:
			ui.Text(p.tr(label) + " · " + p.tr("读取失败")).Style(s.TextColor(p.dim))
		default:
			option(label, label, on, func() {
				if on {
					a.desktopAction(disable)
				} else {
					a.desktopAction(enable)
				}
			})
		}
	}
	line("系统集成", func() {
		entry("登录启动", state.Login, state.LoginConflict, state.LoginFailed, hw.AddLogin, hw.RemoveLogin)
		entry("开始菜单", state.Shortcut, state.ShortcutConflict, state.ShortcutFailed, hw.AddShortcut, hw.RemoveShortcut)
		if !working {
			option("核对系统设置", "刷新", false, func() { a.desktopAction(hw.Inspect) })
		}
	})
	msg := "登录后以普通权限静默启动。开始菜单快捷方式打开设置。"
	if a.source.Get() != hw.Live {
		msg = "模拟模式不会更改登录任务、快捷方式或日志。"
	} else if a.system.user.DifferentUser {
		msg = "桌面与进程账户不同，已暂停设置和硬件写入。"
	} else if a.configErr != nil {
		msg = "配置读取失败，已停用硬件控制"
	} else if a.system.store.Fallback {
		msg = "程序目录不可写，已改用用户配置。"
	}
	ui.Text(p.tr(msg)).Style(s.TextColor(p.dim), s.FontSize(12))
	line("诊断", func() {
		option("记录日志", "记录日志", c.Diagnostics, func() {
			a.configure(func(v *settings) { v.Diagnostics = !v.Diagnostics })
			a.diagnose(logEnabled, 0)
		})
		option("查看关于", "关于", false, func() { a.page.Set("关于") })
		if a.system.logFailed.Get() && c.Diagnostics && a.source.Get() == hw.Live {
			ui.Text(p.tr("日志写入失败"))
		}
	})
}

func (a *panel) about(p palette, r *hw.Report, line func(string, func()), option func(string, string, bool, func()), note func(string), rule func()) {
	sim := a.source.Get() != hw.Live
	pair := func(key, value string) {
		line(key, func() {
			value = labelOr(strings.TrimSpace(value), "—")
			// Paths, model strings and firmware identifiers are literal data.
			ui.Text(value).Style(s.TextColor(p.text), s.Shrink(1), s.NoWrap(true)).Tooltip(value)
		})
	}
	pair(title, version+"  ·  Windows x64")
	pair("设备", r.Model+"  "+r.Board)
	pair("BIOS", r.BIOS)
	pair("固件接口", labelOr(r.Firmware.Dialect, p.tr(r.Firmware.ModeState.String())))
	rule()
	store := a.system.store
	mode := "用户配置"
	if sim {
		mode = "模拟 · 仅本次有效"
	} else if a.configErr != nil {
		mode = "配置无法读取"
	} else if store.Fallback {
		mode = "程序目录不可写，已改用用户配置。"
	} else if store.Migrated {
		mode = "便携模式 · 已复制用户配置，原文件保留"
	} else if store.Portable {
		mode = "便携模式"
	}
	pair("存储位置", p.tr(mode))
	if !sim && store.Path != "" {
		pair("配置文件", store.Path)
		pair("日志文件", store.logPath())
		line("路径", func() {
			option("复制配置路径", "复制配置路径", false, func() { a.copyText(store.Path) })
			option("复制日志路径", "复制日志路径", false, func() { a.copyText(store.logPath()) })
		})
	}
	note("日志仅记录时间、事件类别和计数。硬件报告不含序列号。")
	rule()
	line("项目", func() {
		link := func(label, url string) {
			option(label, label, false, func() {
				if sim {
					a.message.Set("模拟 · " + url)
					return
				}
				if mygo.Shell.OpenExternal(url) != nil {
					a.feedback("无法打开链接")
				}
			})
		}
		link("项目主页", projectURL)
		link("发布页面", projectURL+"/releases")
		link("MyGo 许可", "https://github.com/egoist/mygo/blob/v1.0.0-beta.18/LICENSE")
	})
	note("仅在点击时打开网页。应用不自动检查或通知新版本。")
}
