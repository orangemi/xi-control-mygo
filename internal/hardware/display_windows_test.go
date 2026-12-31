package hardware

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestInternalPanel(t *testing.T) {
	if unsafe.Sizeof(devMode{}) != 220 || unsafe.Sizeof(displayPath{}) != 72 {
		t.Fatal("unexpected Win32 layout")
	}
	internal := displayPath{Source: pathSource{ID: 1}, Target: pathTarget{Technology: 11}}
	external := displayPath{Source: pathSource{ID: 2}, Target: pathTarget{Technology: 5}}
	if _, ok := internalSource([]displayPath{external}); ok {
		t.Fatal("external only")
	}
	if _, ok := internalSource([]displayPath{internal, external}); !ok {
		t.Fatal("extended desktop")
	}
	external.Source = internal.Source
	if _, ok := internalSource([]displayPath{internal, external}); ok {
		t.Fatal("clone")
	}
}

func TestReadOnlySample(t *testing.T) {
	if os.Getenv("XI_READ_METERS") == "" {
		t.Skip("opt-in laptop check")
	}
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	var got bool
	Samples(ctx, true, func(m Sample) {
		got = m.Bright != nil || m.Percent != nil || m.Lux != nil
		t.Log("brightness", m.Bright != nil, "battery", m.Percent != nil, "ambient", m.Lux != nil, "rates", m.Display.Rates)
		stop()
	})
	if !got {
		t.Fatal("no meter readings")
	}
}
