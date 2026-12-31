package hardware

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestTouchpadDescriptor(t *testing.T) {
	if unsafe.Sizeof(valueCaps{}) != 72 || unsafe.Sizeof(hidCaps{}) != 64 {
		t.Fatal("invalid HID layouts")
	}
	if os.Getenv("XI_READ_METERS") == "" {
		t.Skip("opt in for descriptor read")
	}
	if unsafe.Sizeof(mouseInput{}) != unsafe.Sizeof(keyInput{}) {
		t.Fatal("incorrect mouse ABI")
	}
	if _, err := volumeStep(0); err != nil {
		t.Log(err)
	}
	var stream levelStream
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	defer stream.close()
	if _, err := stream.step(ctx, 0); err != nil {
		t.Log("brightness read", err)
	} else {
		t.Log("read brightness without writing")
	}
	devices, err := collections(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devices {
		if d.Kind != "touchpad" || d.Virtual || d.Problem != 0 {
			continue
		}
		var info PadInfo
		detectPad(d, &info)
		t.Logf("raw=%t, width=%d, pressure=%t, haptic channel=%t", info.Raw, info.WidthMM, info.Pressure, info.Haptic)
		if info.Raw {
			for range 2 {
				// Register and release the raw receiver without mapping any
				// actions or installing a mouse hook.
				ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
				err := readPad(ctx, d, PadOptions{}, func(PadStep) { t.Error("unexpected action") })
				cancel()
				if err != context.DeadlineExceeded {
					t.Fatal("raw receiver", err)
				}
			}
		}
		if info.Haptic && os.Getenv("XI_READ_FORCE") == "yes" {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			state, err := ReadForce(ctx, d)
			cancel()
			t.Log("vibration pressure slide heavy", state, err)
		}
		if p, err := rawDescriptor(d); err == nil {
			t.Logf("links=%v x=%d y=%d size=%d count=%v", p.links, p.x.Max, p.y.Max, p.size, p.hasCount)
		} else {
			t.Log(err)
		}
	}
}
