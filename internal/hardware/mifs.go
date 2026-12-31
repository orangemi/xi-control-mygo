package hardware

import "strconv"

// Firmware is decoded from GET replies only. A zero limit is never data.
type Firmware struct {
	AdapterKnown          bool
	AdapterWatts, Health  int
	Dialect               string
	ModeState, LimitState State
	Mode                  string
	Limit                 int `json:",omitempty"`
}

func (f Firmware) ModeLabel() string {
	if f.ModeState != OK {
		return f.ModeState.String()
	}
	return f.Mode
}

func (f Firmware) LimitLabel() string {
	if f.LimitState != OK {
		return f.LimitState.String()
	}
	return strconv.Itoa(f.Limit) + "%"
}

type reply struct {
	Adapter, Health []byte
	Outcome         string
	Status          State
	Mode, Limit     []byte
	LimitError      State
}

func unavailable(s State) Firmware {
	return Firmware{ModeState: s, LimitState: s}
}

// Classic encodes status in byte 1 and data in bytes 4 and 6. Echo
// mirrors the command in byte 1. Its charge response just echoes the
// subcommand, which must never be interpreted as a percentage.
func decode(r reply) Firmware {
	if r.Status != OK {
		return unavailable(r.Status)
	}
	if len(r.Mode) < 3 {
		return unavailable(Unknown)
	}
	f := unavailable(Unknown)
	switch r.Mode[1] {
	case 0x08:
		f.Dialect = "Echo"
		f.Mode = modeName(r.Mode[2])
		f.LimitState = Unsupported
	case 0x80, 0xe0:
		f.Dialect = "Classic"
		if len(r.Adapter) > 6 && r.Adapter[1] == 0x80 && r.Adapter[6] != 255 {
			f.AdapterKnown = true
			f.AdapterWatts = int(r.Adapter[6])
		}
		if len(r.Health) > 6 && r.Health[1] == 0x80 && r.Health[6] <= 100 {
			f.Health = int(r.Health[6])
		}
		if r.Mode[1] == 0xe0 {
			f.ModeState = Rejected
		} else if len(r.Mode) > 4 {
			f.Mode = modeName(r.Mode[4])
		}
		switch {
		case r.LimitError != "":
			f.LimitState = r.LimitError
		case len(r.Limit) > 1 && r.Limit[1] == 0xe0:
			f.LimitState = Rejected
		case len(r.Limit) > 6 && r.Limit[1] == 0x80:
			f.Limit = map[byte]int{0: 100, 1: 80, 4: 80, 5: 70, 6: 60, 7: 50, 8: 40}[r.Limit[6]]
			if f.Limit != 0 {
				f.LimitState = OK
			}
		}
	}
	if f.Mode != "" {
		f.ModeState = OK
	}
	return f
}

func modeName(code byte) string {
	return map[byte]string{1: "均衡", 2: "静音", 3: "高性能", 4: "全速", 9: "智能", 10: "节能"}[code]
}
