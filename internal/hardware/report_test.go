package hardware

import (
	"context"
	"encoding/json"
	"testing"
)

func TestFirmwareWireFormats(t *testing.T) {
	tests := []struct {
		json string
		want Firmware
	}{
		{`{"Status":"ok","Mode":[0,128,0,0,9],"Limit":[0,128,0,0,0,0,6]}`, Firmware{Dialect: "Classic", ModeState: OK, LimitState: OK, Mode: "智能", Limit: 60}},
		{`{"Status":"ok","Mode":[0,8,1],"Limit":[0,16,2]}`, Firmware{Dialect: "Echo", ModeState: OK, LimitState: Unsupported, Mode: "均衡", Limit: 0}},
		{`{"Status":"ok","Mode":[0,224,0],"Limit":[0,128,0,0,0,0,0]}`, Firmware{Dialect: "Classic", ModeState: Rejected, LimitState: OK, Mode: "", Limit: 100}},
		{`{"Status":"ok","Mode":[0,128,0,0,10],"LimitError":"denied"}`, Firmware{Dialect: "Classic", ModeState: OK, LimitState: Denied, Mode: "节能", Limit: 0}},
		{`{"Status":"ok","Mode":[0,128,0,0,99],"Limit":[0,128,0]}`, Firmware{Dialect: "Classic", ModeState: Unknown, LimitState: Unknown, Mode: "", Limit: 0}},
		{`{"Status":"ok","Mode":[0,8]}`, unavailable(Unknown)},
		{`{"Status":"ok","Mode":[0,13,1]}`, unavailable(Unknown)},
		{`{"Status":"denied"}`, unavailable(Denied)},
	}
	for _, tc := range tests {
		var raw reply
		if err := json.Unmarshal([]byte(tc.json), &raw); err != nil {
			t.Fatal(err)
		}
		if got := decode(raw); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.json, got, tc.want)
		}
	}
}

func TestChargeCodes(t *testing.T) {
	for code, pct := range map[byte]int{0: 100, 1: 80, 4: 80, 5: 70, 6: 60, 7: 50, 8: 40, 2: 0, 99: 0} {
		f := decode(reply{Status: OK, Mode: []byte{0, 128, 0, 0, 3}, Limit: []byte{0, 128, 0, 0, 0, 0, code}})
		if f.Limit != pct || (f.LimitState == OK) != (pct > 0) {
			t.Errorf("code %d: %+v", code, f)
		}
	}
}

func TestDeviceStatus(t *testing.T) {
	r := NewReader(Classic).Read(t.Context())
	if r.DeviceStatus("touchscreen") != "已开启" {
		t.Fatal(r.Devices)
	}
	r.Devices[1].Problem = 22
	if r.DeviceStatus("touchscreen") != "已禁用" {
		t.Fatal("virtual collection masked disabled physical device")
	}
	r.Devices[0].Virtual = false
	if r.DeviceStatus("touchscreen") != "多个候选" {
		t.Fatal("ambiguous selection")
	}
}

func TestSources(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for scene, want := range map[Scenario]State{Classic: OK, Echo: OK, Refusal: Rejected, Absent: Missing, Slow: Timeout} {
		r := NewReader(scene).Read(ctx)
		if r.Firmware.ModeState != want || r.Source != string(scene) || !json.Valid(r.JSON()) {
			t.Errorf("%s: %+v", scene, r)
		}
	}
}

func TestPartialReport(t *testing.T) {
	p := Probe{
		Inventory: func(context.Context) Inventory { return Inventory{Model: "test", Light: OK} },
		Firmware:  func(ctx context.Context) Firmware { <-ctx.Done(); return unavailable(Timeout) },
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := p.Read(ctx)
	if r.Light != OK || r.Model != "test" || r.Firmware.ModeState != Timeout {
		t.Fatal(r)
	}
}
