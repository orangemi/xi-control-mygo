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
func WatchMi(context.Context, func(KeyEvent))                             {}

func (System) SetLid(string, int, int) error                 { return ErrAccess }
func (System) SetOverlay(bool, Policy, string) error         { return ErrAccess }
func (System) SetRate(Display, int) error                    { return ErrAccess }
func (System) SetBrightness(context.Context, int, int) error { return ErrAccess }
func (System) ScreenOff() error                              { return ErrAccess }
func ReadLid(string) *int                                    { return nil }
func PlayAlert(string) error                                 { return ErrAccess }

func Samples(context.Context, bool, func(Sample)) {}

func LiveMetrics(context.Context, int, func(Metrics)) error { return ErrAccess }

func Shortcut(string) error { return ErrAccess }

func Launch(context.Context, LaunchTarget) error { return ErrAccess }
func Microphone(*bool) (bool, error)             { return false, ErrAccess }

func ReadMode(context.Context) Firmware { return unavailable(Unsupported) }

func (System) SetCurtain(_ context.Context, _ Device, old, _ CurtainValue) (CurtainValue, error) {
	return old, ErrAccess
}

func WatchPad(context.Context, Device, PadOptions, func(PadStep, error)) error { return ErrAccess }
func ReadForce(context.Context, Device) (Force, error)                         { return Force{}, ErrAccess }
func SetForce(context.Context, Device, ForceField, int, int) error             { return ErrAccess }

func InteractiveProfile() (DesktopUser, error) { return DesktopUser{}, ErrAccess }
func ApplyDesktop(context.Context, DesktopUser, DesktopAction) (DesktopState, error) {
	return DesktopState{}, ErrAccess
}
