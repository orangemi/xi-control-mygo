//go:build !windows

package hardware

import "context"

func systemProbe() Reader {
	return Probe{
		Inventory: func(context.Context) Inventory { return Inventory{Issues: []string{"本机检测需要 Windows"}} },
		Firmware:  func(context.Context) Firmware { return unavailable(Unsupported) },
	}
}
