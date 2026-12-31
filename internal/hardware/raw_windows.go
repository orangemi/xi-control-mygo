package hardware

import (
	"context"
	"encoding/binary"
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	usageValue      = hidDLL.NewProc("HidP_GetUsageValue")
	getUsages       = hidDLL.NewProc("HidP_GetUsages")
	getRawData      = user32.NewProc("GetRawInputData")
	registerRaw     = user32.NewProc("RegisterRawInputDevices")
	getMessage      = user32.NewProc("GetMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	padReader       sync.Mutex
)

func (p *rawPad) value(data []byte, page, link, usage uint16) (uint32, bool) {
	var v uint32
	rc, _, _ := usageValue.Call(0, uintptr(page), uintptr(link), uintptr(usage), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&p.data[0])), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	return v, rc == hidSuccess
}

func (p *rawPad) touch(data []byte, link uint16) (bool, bool) {
	var usages [32]uint16
	count := uint32(len(usages))
	rc, _, _ := getUsages.Call(0, 13, uintptr(link), uintptr(unsafe.Pointer(&usages[0])), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&p.data[0])), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if rc != hidSuccess || int(count) > len(usages) {
		return false, false
	}
	var tip, confident bool
	for _, u := range usages[:count] {
		tip = tip || u == 0x42
		confident = confident || u == 0x47
	}
	return tip, confident
}
func normalized(v uint32, cap valueCaps) float64 {
	return max(0, min(1, (float64(v)-float64(cap.Min))/(float64(cap.Max)-float64(cap.Min))))
}

func (p *rawPad) frame(data []byte, pressure bool, handle func([]Contact)) {
	if len(data) != p.size || len(data) == 0 || p.x.ReportID != 0 && data[0] != p.x.ReportID {
		return
	}
	var buffer [16]Contact
	contacts := buffer[:0]
	for _, link := range p.links {
		tip, confidence := p.touch(data, link)
		if !tip {
			continue
		}
		x, okX := p.value(data, 1, link, 0x30)
		y, okY := p.value(data, 1, link, 0x31)
		if !okX || !okY {
			continue
		}
		id, ok := p.value(data, 13, link, 0x51)
		if !ok {
			id = uint32(link)
		}
		c := Contact{ID: id, X: normalized(x, p.x), Y: normalized(y, p.y), Palm: !confidence}
		if pressure && confidence {
			c.Pressure, _ = p.value(data, 13, link, 0x30)
		}
		contacts = append(contacts, c)
	}
	// Hybrid devices can report more contacts than fit in a packet.
	if p.hasCount {
		n, ok := p.value(data, 13, 0, 0x54)
		if ok && n > 1 && len(contacts) < 2 {
			contacts = buffer[:2]
		}
	}
	handle(contacts)
}

type rawHeader struct {
	Kind, Size    uint32
	Device, Param uintptr
}
type rawRegistration struct {
	Page, Usage uint16
	Flags       uint32
	Window      uintptr
}
type padMessage struct {
	Window  uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func (p *rawPad) input(lparam uintptr, pressure bool, handle func([]Contact)) {
	var data [8192]byte
	n := uint32(len(data))
	header := int(unsafe.Sizeof(rawHeader{}))
	rc, _, _ := getRawData.Call(lparam, 0x10000003, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&n)), uintptr(header))
	if rc < uintptr(header+8) || rc > uintptr(len(data)) {
		return
	}
	head := (*rawHeader)(unsafe.Pointer(&data[0]))
	if head.Kind != 2 || head.Device != p.handle {
		return
	}
	body := data[header:rc]
	size, count := int(binary.LittleEndian.Uint32(body)), int(binary.LittleEndian.Uint32(body[4:]))
	if size <= 0 || size != p.size || count < 1 || count > (len(body)-8)/size {
		return
	}
	for i := 0; i < count; i++ {
		p.frame(body[8+size*i:8+size*(i+1)], pressure, handle)
	}
}
func registration(window uintptr, flags uint32) error {
	r := rawRegistration{13, 5, flags, window}
	ok, _, err := registerRaw.Call(uintptr(unsafe.Pointer(&r)), 1, unsafe.Sizeof(r))
	if ok == 0 {
		return err
	}
	return nil
}

// Windows has one raw-input receiver per usage per process. Serialize
// teardown with restart so an old registration cannot remove a new one.
func readPad(ctx context.Context, d Device, opt PadOptions, emit func(PadStep)) error {
	padReader.Lock()
	defer padReader.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	p, err := rawDescriptor(d)
	if err != nil {
		return err
	}
	width := p.width()
	if width == 0 {
		width = 140
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	win, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if win == 0 {
		return err
	}
	defer user32.NewProc("DestroyWindow").Call(win)
	if err := registration(win, 0x2100); err != nil {
		return err
	}
	defer registration(0, 1)
	const wake = 0x8001
	off := context.AfterFunc(ctx, func() { user32.NewProc("PostMessageW").Call(win, wake, 0, 0) })
	defer off()
	var g PadGesture
	var mouse *padMouse
	if MouseAction(opt.Heavy) {
		mouse, err = installMouse(win, opt.Heavy)
		if err != nil {
			return err
		}
		defer mouse.stop()
	}
	handle := func(contacts []Contact) {
		if ctx.Err() != nil {
			return
		}
		step := g.Update(contacts, opt, width)
		if mouse != nil {
			// Don't defer clicks during an edge slide, drag or multi-touch.
			single := len(contacts) == 1 && !contacts[0].Palm && g.axis == ""
			mouse.contact(single && (!g.blocked || step.Heavy || !mouse.early.IsZero()), step.Heavy)
			if step.Heavy {
				return
			}
		}
		if step.Heavy || step.Delta != 0 {
			emit(step)
		}
	}
	var msg padMessage
	for ctx.Err() == nil {
		rc, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(rc) < 0 {
			return err
		}
		if rc == 0 || msg.ID == wake {
			break
		}
		switch msg.ID {
		case 0xff:
			p.input(msg.L, opt.Heavy != "", handle)
		case 0xfe:
			if msg.W == 2 && msg.L == p.handle {
				return errors.New("触控板已断开")
			}
		case 0x113:
			if mouse != nil && msg.W == 1 {
				mouse.timeout()
			}
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return ctx.Err()
}
