package hardware

import (
	"context"
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const precisionKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\PrecisionTouchPad`
const bottomName = "SuperCurtainBottom"

func readBottom(key registry.Key) (CurtainValue, error) {
	value, typ, err := key.GetIntegerValue(bottomName)
	if errors.Is(err, registry.ErrNotExist) {
		return CurtainValue{}, nil
	}
	if err != nil {
		return CurtainValue{}, err
	}
	if typ != registry.DWORD {
		return CurtainValue{}, ErrChanged
	}
	return CurtainValue{Exists: true, Value: uint32(value)}, nil
}

func padInfo() PadInfo {
	var info PadInfo
	if key, err := registry.OpenKey(registry.CURRENT_USER, precisionKey, registry.QUERY_VALUE); err == nil {
		v, t, e := key.GetIntegerValue("AAPThreshold")
		info.HighestSensitivity = e == nil && t == registry.DWORD && v == 0
		key.Close()
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, precisionKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		info.State = OK
		return info
	}
	if err != nil {
		info.State = Denied
		return info
	}
	defer key.Close()
	info.Bottom, err = readBottom(key)
	info.State = OK
	if err != nil {
		info.State = Failed
	}
	return info
}

// Revalidate the unique physical touchpad immediately before changing the
// machine policy. A property change restarts that collection, never its bus.
func (System) SetCurtain(ctx context.Context, d Device, old, want CurtainValue) (CurtainValue, error) {
	if !Elevated() {
		return old, ErrAccess
	}
	if d.Kind != "touchpad" || d.Problem != 0 || d.Virtual || d.Instance == "" {
		return old, ErrChanged
	}
	actual := old
	_, err := collections(&target{expected: d, apply: func(set windows.DevInfo, info *windows.DevInfoData) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, precisionKey, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		current, err := readBottom(key)
		if err != nil {
			return err
		}
		if current != old {
			actual = current
			return ErrChanged
		}
		if want.Exists {
			err = key.SetDWordValue(bottomName, want.Value)
		} else {
			err = key.DeleteValue(bottomName)
		}
		if err != nil {
			return err
		}
		actual = want
		got, err := readBottom(key)
		if err != nil {
			return err
		}
		actual = got
		if actual != want {
			return ErrChanged
		}
		params := windows.PropChangeParams{ClassInstallHeader: *windows.MakeClassInstallHeader(windows.DIF_PROPERTYCHANGE), StateChange: windows.DICS_PROPCHANGE, Scope: windows.DICS_FLAG_CONFIGSPECIFIC}
		err = set.SetClassInstallParams(info, &params.ClassInstallHeader, uint32(unsafe.Sizeof(params)))
		runtime.KeepAlive(&params)
		if err == nil {
			err = set.CallClassInstaller(windows.DIF_PROPERTYCHANGE, info)
		}
		if err == nil {
			// A successful property-change request may still require a reboot.
			if params, check := set.DeviceInstallParams(info); check == nil && params.Flags&(windows.DI_NEEDRESTART|windows.DI_NEEDREBOOT) != 0 {
				return errors.New("已保存触控板设置，请重启 Windows 后检查")
			}
		}
		if err != nil {
			return errors.New("已保存触控板设置，请重新登录后检查")
		}
		return nil
	}})
	return actual, err
}
