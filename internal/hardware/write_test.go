package hardware

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestFirmwareRequests(t *testing.T) {
	f := Firmware{Dialect: "Classic", ModeState: OK, LimitState: OK, Mode: "智能", Limit: 80}
	for _, n := range []int{10, 55, -1, 90, 101} {
		if _, err := parameters(f, "", n); err == nil {
			t.Fatal(n)
		}
	}
	for _, m := range Modes {
		if _, err := parameters(f, m, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := parameters(f, "bad", 0); err == nil {
		t.Fatal("mode")
	}
	if _, err := parameters(f, "高性能", 80); err == nil {
		t.Fatal("mixed")
	}
	f.Dialect = "Echo"
	if _, err := parameters(f, "", 100); err == nil {
		t.Fatal("echo limit")
	}
	r := reply{Status: OK, Mode: []byte{0, 8, 9}, Outcome: "sent"}
	if _, err := verify(f, r, "静音", 0); !errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	r.Mode[2] = 2
	if _, err := verify(f, r, "静音", 0); err != nil {
		t.Fatal(err)
	}
	r.Mode = []byte{0, 8}
	if _, err := verify(f, r, "静音", 0); err == nil || errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
}
func TestCollectionFilter(t *testing.T) {
	id := "HID\\VEN_REAL\\a"
	for _, parent := range []string{"", "ROOT\\VHF", "vhf\\device", "SWD\\test"} {
		if usable(id, parent) {
			t.Fatal(parent)
		}
	}
	if usable("PCI\\a", "ACPI\\b") || !usable(id, "PCI\\parent") {
		t.Fatal("target must be HID leaf")
	}
	ids := []string{"HID_DEVICE_UP:000D_U:0004", "HID\\VID_0&UP:000D_U:0004"}
	if usage(ids) != "touchscreen" || usage(append(ids, "UP:000D_U:0005")) != "" || usage([]string{"UP:000D_U:00050"}) != "" {
		t.Fatal(ids)
	}
	r := Report{Inventory: Inventory{Boot: "private boot", Devices: []Device{{Instance: id}}}}
	if bytes.Contains(r.JSON(), []byte("private")) || strings.Contains(string(r.JSON()), "VEN_REAL") {
		t.Fatal("private snapshot")
	}
}
