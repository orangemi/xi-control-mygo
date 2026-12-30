package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
	hw "github.com/orangemi/xi-control-mygo/internal/hardware"
)

// Opt in on an interactive Windows desktop. App.Run needs the main
// goroutine, so this check cannot run inside a regular Test function.
func TestMain(m *testing.M) {
	path := os.Getenv("XI_SMOKE_CAPTURE")
	if path == "" {
		os.Exit(m.Run())
	}
	var failure error
	mygo.App.WhenReady(func() {
		w := start(hw.Classic)
		time.AfterFunc(time.Second, func() {
			mygo.RunOnMain(func() {
				defer mygo.App.Quit()
				if !w.IsVisible() {
					failure = fmt.Errorf("panel did not open")
					return
				}
				data, err := w.CapturePage()
				if err != nil {
					failure = err
					return
				}
				failure = os.WriteFile(path, data, 0600)
				w.Close()
				if w.IsVisible() || w.IsDestroyed() {
					failure = fmt.Errorf("closing panel did not minimize to tray")
				}
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	if failure != nil {
		panic(failure)
	}
}
