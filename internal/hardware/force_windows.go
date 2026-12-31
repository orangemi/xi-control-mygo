package hardware

import (
	"context"
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var forceLock sync.Mutex

type vendorHandle windows.Handle

func (h vendorHandle) wait(ctx context.Context) error { return settle(ctx) }
func (h vendorHandle) send(f packet) error {
	ok, _, err := hidDLL.NewProc("HidD_SetOutputReport").Call(uintptr(h), uintptr(unsafe.Pointer(&f[0])), uintptr(len(f)))
	if byte(ok) == 0 {
		return err
	}
	return nil
}
func (h vendorHandle) receive() (packet, error) {
	f := packet{13}
	ok, _, err := hidDLL.NewProc("HidD_GetInputReport").Call(uintptr(h), uintptr(unsafe.Pointer(&f[0])), uintptr(len(f)))
	if byte(ok) == 0 {
		return packet{}, err
	}
	return f, nil
}
func forceOpen(d Device) (vendorHandle, error) {
	path, err := vendorPath(d)
	if err != nil {
		return 0, err
	}
	h, err := openHID(path, windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		return 0, err
	}
	if !forceChannel(h) {
		windows.CloseHandle(h)
		return 0, ErrChanged
	}
	return vendorHandle(h), nil
}
func (h vendorHandle) close() { windows.CloseHandle(windows.Handle(h)) }

func ReadForce(ctx context.Context, d Device) (Force, error) {
	forceLock.Lock()
	defer forceLock.Unlock()
	h, err := forceOpen(d)
	if err != nil {
		return Force{}, err
	}
	defer h.close()
	return readForceState(ctx, h)
}
func SetForce(ctx context.Context, d Device, field ForceField, before, level int) error {
	if !Elevated() {
		return ErrAccess
	}
	forceLock.Lock()
	defer forceLock.Unlock()
	h, err := forceOpen(d)
	if err != nil {
		return err
	}
	defer h.close()
	return changeForce(ctx, h, field, before, level)
}

func pulse(h vendorHandle) error {
	if h == 0 {
		return errors.New("触控板振感通道不可用")
	}
	if !forceLock.TryLock() {
		return nil
	}
	defer forceLock.Unlock()
	return h.send(effect(2, 0x32))
}
