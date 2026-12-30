package hardware

import (
	"context"
	"time"
)

type Scenario string

const (
	Live    Scenario = "live"
	Classic Scenario = "classic"
	Echo    Scenario = "echo"
	Absent  Scenario = "missing"
	Refusal Scenario = "rejected"
	Slow    Scenario = "timeout"
)

var Scenarios = []Scenario{Live, Classic, Echo, Absent, Refusal, Slow}

func (s Scenario) Label() string {
	return map[Scenario]string{Live: "本机", Classic: "Classic", Echo: "Echo", Absent: "缺失", Refusal: "拒绝", Slow: "超时"}[s]
}

func NewReader(s Scenario) Reader {
	if s == Live {
		return systemProbe()
	}
	return simulator(s)
}

type simulator Scenario

func (s simulator) Read(ctx context.Context) Report {
	percent, online, charging := 72, true, true
	inv := Inventory{Model: "Xiaomi Book Pro 14", Board: "TM2424", BIOS: "DEMO",
		Percent: &percent, Online: &online, Charging: &charging,
		HID: OK, Devices: []Device{{"", "touchscreen", true, 0}, {"", "touchscreen", false, 0}, {"", "touchpad", false, 0}},
		Panel: OK, Brightness: OK, Light: OK, Temperature: OK}
	raw := reply{Status: OK, Mode: []byte{0, 0x80, 0, 0, 9}, Limit: []byte{0, 0x80, 0, 0, 0, 0, 1}}
	switch Scenario(s) {
	case Echo:
		inv.Model, inv.Board = "Redmi Book Pro 15", "TM2113"
		inv.Devices = inv.Devices[2:]
		inv.Light = Missing
		raw = reply{Status: OK, Mode: []byte{0, 8, 2}}
	case Absent:
		inv.Model, inv.Board = "通用笔记本", "DEMO"
		inv.Devices = nil
		inv.Light, inv.Temperature = Missing, Missing
		raw = reply{Status: Missing}
	case Refusal:
		raw.Mode[1] = 0xe0
		raw.Limit[1] = 0xe0
	case Slow:
		select {
		case <-time.After(800 * time.Millisecond):
		case <-ctx.Done():
		}
		raw = reply{Status: Timeout}
	}
	return Report{Source: string(s), Time: time.Now(), Inventory: inv, Firmware: decode(raw)}
}
