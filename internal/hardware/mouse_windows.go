package hardware

import (
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Hook and raw input callbacks run on the same locked thread. The hook is
// installed only for the three replacement clicks. Never delay injected input.
type padMouse struct {
	win, hook uintptr
	action    string
	single    bool
	early     time.Time
	gate      clickGate
}
type mouseEvent struct {
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}
type mouseInput struct {
	Kind              uint32
	_                 [unsafe.Sizeof(uintptr(0)) - 4]byte
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}

var (
	currentMouse   atomic.Pointer[padMouse]
	mouseCallback  = windows.NewCallback(padMouseProc)
	nextMouse      = user32.NewProc("CallNextHookEx")
	setMouseTimer  = user32.NewProc("SetTimer")
	killMouseTimer = user32.NewProc("KillTimer")
	sendInput      = user32.NewProc("SendInput")
)

func installMouse(win uintptr, action string) (*padMouse, error) {
	m := &padMouse{win: win, action: action}
	hook, _, err := user32.NewProc("SetWindowsHookExW").Call(14, mouseCallback, 0, 0)
	if hook == 0 {
		return nil, err
	}
	m.hook = hook
	currentMouse.Store(m)
	return m, nil
}
func (m *padMouse) stop() {
	currentMouse.Store(nil)
	user32.NewProc("UnhookWindowsHookEx").Call(m.hook)
	killMouseTimer.Call(m.win, 1)
	if m.gate.pending {
		mouseSend(2)
	}
}
func mouseSend(flags ...uint32) bool {
	var events [4]mouseInput
	for i, f := range flags {
		events[i].Flags = f
	}
	rc, _, _ := sendInput.Call(uintptr(len(flags)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	return int(rc) == len(flags)
}
func (m *padMouse) replace(now time.Time) {
	if !m.gate.heavy(now) {
		return
	}
	killMouseTimer.Call(m.win, 1)
	var sent bool
	switch m.action {
	case "右击":
		sent = mouseSend(8, 16)
	case "中击":
		sent = mouseSend(32, 64)
	case "双击":
		sent = mouseSend(2, 4, 2, 4)
	}
	if !sent {
		// Preserve the original click on release if replacement failed.
		m.gate.consumed = false
		m.gate.pending = true
	}
}
func (m *padMouse) contact(single, heavy bool) {
	m.single = single
	if !single || !heavy && !m.early.IsZero() && time.Since(m.early) >= 50*time.Millisecond {
		m.single = false
		m.early = time.Time{}
		return
	}
	if !heavy {
		return
	}
	now := time.Now()
	if m.gate.pending {
		m.replace(now)
	} else {
		m.early = now
	}
}
func (m *padMouse) timeout() {
	if m.gate.pending && !time.Now().Before(m.gate.until) {
		m.gate.pending = false
		mouseSend(2)
	}
	if !m.gate.pending {
		killMouseTimer.Call(m.win, 1)
	}
}
func padMouseProc(code int32, msg uintptr, data *mouseEvent) uintptr {
	m := currentMouse.Load()
	if code >= 0 && m != nil && data != nil && data.Flags&1 == 0 {
		now := time.Now()
		switch msg {
		case 0x201:
			if m.single && m.gate.down(data.X, data.Y, now) {
				if timer, _, _ := setMouseTimer.Call(m.win, 1, uintptr(clickWindow/time.Millisecond), 0); timer == 0 {
					m.gate = clickGate{}
					break
				}
				if now.Sub(m.early) < 50*time.Millisecond {
					m.replace(now)
				}
				m.early = time.Time{}
				return 1
			}
		case 0x202:
			swallow, click := m.gate.up()
			if swallow {
				killMouseTimer.Call(m.win, 1)
				if click {
					mouseSend(2, 4)
				}
				return 1
			}
		case 0x200:
			if m.gate.drag(data.X, data.Y, now) {
				killMouseTimer.Call(m.win, 1)
				mouseSend(2)
			}
		}
	}
	rc, _, _ := nextMouse.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(data)))
	return rc
}
