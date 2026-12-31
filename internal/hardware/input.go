package hardware

type KeyEvent struct {
	Status       string
	Code, Value  byte
	MissingValue bool
}
type LaunchTarget struct{ Path, Arguments string }

type CurtainValue struct {
	Exists bool
	Value  uint32 // HIMETRIC, 100 units/mm
}
type PadInfo struct {
	Raw, Pressure, Haptic bool
	WidthMM               int
	State                 State
	Bottom                CurtainValue
	HighestSensitivity    bool
}
