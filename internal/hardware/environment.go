package hardware

import (
	"context"
	"errors"
)

// ErrLidApplied means the AC value was written, but activation or
// verification failed. The caller still owns the recovery record.
var ErrLidApplied = errors.New("已写入接电合盖策略，未确认生效")

// Nil readings are unavailable. A real reading of zero is significant for
// brightness, ambient light, cycle count and battery power.
type Environment struct {
	Touchpad                              PadInfo
	Bright                                *int
	Lux                                   *float64
	FullMWh, DesignMWh, Cycles, BatteryMW *int
	Display                               Display
	Policy                                Policy
}

type Display struct {
	Name                     string `json:"-"`
	Width, Height, Depth, Hz int
	Rates                    []int
}

type Policy struct {
	Scheme   string
	Overlay  string
	LidAC    *int
	Adaptive *bool
	Service  string
}

const BalancedPlan = "{381B4222-F694-41F0-9685-FF5BB260DF2E}"

type Platform interface {
	SetOverlay(ac bool, before Policy, mode string) error
	SetLid(scheme string, before, want int) error
	SetRate(Display, int) error
	SetBrightness(context.Context, int, int) error
	ScreenOff() error
}

type Sample struct {
	Bright, Percent, BatteryMW *int
	Lux                        *float64
	Adaptive                   *bool
	Display                    Display
}
