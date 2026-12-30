package main

import (
	"bytes"
	"context"
	"flag"
	"image/png"
	"log"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

const (
	title    = "Xi Control MyGo"
	version  = "0.0.1"
	deadline = 12 * time.Second
)

func main() {
	source := flag.String("source", "live", "live, classic, echo, missing, rejected, timeout")
	output := flag.String("report", "", "write a read-only JSON snapshot and exit (new file, or - for stdout)")
	flag.Parse()
	scenario := hw.Scenario(*source)
	if !slices.Contains(hw.Scenarios, scenario) {
		log.Fatal("unknown source: ", scenario)
	}
	if *output != "" {
		if err := export(*output, scenario); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.SetName(title)
	mygo.App.WhenReady(func() { start(scenario) })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func export(path string, source hw.Scenario) error {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	data := hw.NewReader(source).Read(ctx).JSON()
	if path == "-" {
		_, err := os.Stdout.Write(data)
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func trayIcon() []byte {
	img := ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.Transparent))
		ui.Image(icons["智能"]).Style(s.Width(32), s.Height(32))
	}, 32, 32, 1)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		panic(err)
	}
	return data.Bytes()
}

func start(initial hw.Scenario) *mygo.Window {
	app := newPanel()
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), ToolTip: title + " · " + version})
	if err != nil {
		log.Fatal(err)
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: title, Width: width, Height: height, Hidden: true,
		Frameless: true, Transparent: true, AlwaysOnTop: true, SkipTaskbar: true,
		DisableResize: true, DisableMaximize: true, DisableShadow: true,
		Content: ui.View(app.view),
	})
	var hiddenAt time.Time
	app.hide = func() { hiddenAt = time.Now(); win.Hide() }
	app.post = win.Update
	app.copyText = mygo.Clipboard.WriteText
	show := func(details bool) {
		app.message.Set("")
		app.details.Set(details)
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		x := wa.X + max(0, (wa.Width-width)/2)
		y := wa.Y + max(0, min(wa.Height*58/100, wa.Height-height-8))
		win.SetPosition(x, y)
		win.Show()
		win.Focus()
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			app.hide()
		}
	})
	win.OnBlur(func() {
		if win.IsVisible() {
			app.hide()
		}
	})
	tray.OnClick(func() {
		// Windows can send blur before the tray mouse-up for the same click.
		if win.IsVisible() {
			app.hide()
		} else if time.Since(hiddenAt) > 250*time.Millisecond {
			show(false)
		}
	})
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "快速设置", Click: func(*mygo.MenuItem, *mygo.Window) { show(false) }},
		{Label: "硬件报告", Click: func(*mygo.MenuItem, *mygo.Window) { show(true) }},
		{Label: "刷新检测", Click: func(*mygo.MenuItem, *mygo.Window) { show(true); app.scan(app.source.Peek()) }},
		mygo.Separator(),
		{Label: "退出", Role: mygo.RoleQuit},
	})
	tray.OnRightClick(func() {
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { app.stop(); tray.Destroy() })
	app.scan(initial)
	show(false)
	return win
}
