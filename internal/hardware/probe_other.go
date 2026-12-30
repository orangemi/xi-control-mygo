//go:build !windows

package hardware

import "context"

func systemProbe() Reader {
	return Probe{
		Inventory: func(context.Context) Inventory { return Inventory{Issues: []string{"本机检测需要 Windows"}} },
		Firmware:  func(context.Context) Firmware { return unavailable(Unsupported) },
	}
}

func Elevated() bool { return false }
func (System) Firmware(context.Context, Firmware, string, int) (Firmware, error) {
	return Firmware{}, ErrAccess
}
func (System) Toggle(context.Context, Device, bool, bool) (Device, error) { return Device{}, ErrAccess }
func WatchMi(context.Context, func(string))                               {}
