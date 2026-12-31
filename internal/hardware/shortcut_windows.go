package hardware

import (
	"errors"
	"unsafe"
)

// INPUT's largest union member is MOUSEINPUT. Pad the keyboard payload
// to its size, preserving pointer alignment on both Windows architectures.
type keyInput struct {
	kind         uint32
	_            [unsafe.Sizeof(uintptr(0)) - 4]byte
	vk, scan     uint16
	flags, stamp uint32
	extra        uintptr
	_            [8]byte
}

func Shortcut(action string) error {
	var keys []uint16
	switch action {
	case "任务视图":
		keys = []uint16{0x5b, 0x09}
	case "投影":
		keys = []uint16{0x5b, 0x50}
	case "播放或暂停":
		keys = []uint16{0xb3}
	case "下一首":
		keys = []uint16{0xb0}
	case "上一首":
		keys = []uint16{0xb1}
	case "停止":
		keys = []uint16{0xb2}
	default:
		return errors.New("未知快捷键")
	}
	events := make([]keyInput, 2*len(keys))
	for i, key := range keys {
		down := keyInput{kind: 1, vk: key}
		if key >= 0x5b {
			down.flags = 1
		} // extended key
		events[i] = down
		down.flags |= 2 // key up
		events[len(events)-1-i] = down
	}
	n, _, err := user32.NewProc("SendInput").Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if int(n) != len(events) {
		return err
	}
	return nil
}
