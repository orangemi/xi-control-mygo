package hardware

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IUnknown, IMMDeviceEnumerator, IMMDevice and IAudioEndpointVolume.
// Stay in one COM apartment and release the interfaces before returning.
type audioObject struct{ methods *[16]uintptr }

func (o *audioObject) release() { syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o))) }

// Microphone uses the default capture endpoint. A nil target only reads.
func Microphone(target *bool) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := windows.NewLazySystemDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) >= 0 {
		defer windows.CoUninitialize()
	} else if uint32(hr) != 0x80010106 {
		return false, errors.New("音频接口初始化失败")
	}
	cls, _ := windows.GUIDFromString("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iid, _ := windows.GUIDFromString("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	volID, _ := windows.GUIDFromString("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	var enum, dev, vol *audioObject
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&cls)), 0, 0x17, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&enum)))
	if int32(hr) < 0 || enum == nil {
		return false, errors.New("音频设备枚举失败")
	}
	defer enum.release()
	hr, _, _ = syscall.SyscallN(enum.methods[4], uintptr(unsafe.Pointer(enum)), 1, 0, uintptr(unsafe.Pointer(&dev)))
	if int32(hr) < 0 || dev == nil {
		return false, errors.New("未检测到默认麦克风")
	}
	defer dev.release()
	hr, _, _ = syscall.SyscallN(dev.methods[3], uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(&volID)), 0x17, 0, uintptr(unsafe.Pointer(&vol)))
	if int32(hr) < 0 || vol == nil {
		return false, errors.New("麦克风不可用")
	}
	defer vol.release()
	if target != nil {
		var mute uintptr
		if *target {
			mute = 1
		}
		hr, _, _ = syscall.SyscallN(vol.methods[14], uintptr(unsafe.Pointer(vol)), mute, 0)
		if int32(hr) < 0 {
			return false, errors.New("麦克风切换失败")
		}
	}
	var state int32
	hr, _, _ = syscall.SyscallN(vol.methods[15], uintptr(unsafe.Pointer(vol)), uintptr(unsafe.Pointer(&state)))
	if int32(hr) < 0 || target != nil && *target != (state != 0) {
		return false, errors.New("麦克风状态未确认")
	}
	return state != 0, nil
}
