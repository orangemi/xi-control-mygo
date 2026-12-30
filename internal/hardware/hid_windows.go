package hardware

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cfg         = windows.NewLazySystemDLL("cfgmgr32.dll")
	parentProc  = cfg.NewProc("CM_Get_Parent")
	idProc      = cfg.NewProc("CM_Get_Device_IDW")
	statusProc  = cfg.NewProc("CM_Get_DevNode_Status")
	disableProc = cfg.NewProc("CM_Disable_DevNode")
	enableProc  = cfg.NewProc("CM_Enable_DevNode")
)

func parentID(node windows.DEVINST) string {
	var parent windows.DEVINST
	var b [512]uint16
	if rc, _, _ := parentProc.Call(uintptr(unsafe.Pointer(&parent)), uintptr(node), 0); rc != 0 {
		return ""
	}
	if rc, _, _ := idProc.Call(uintptr(parent), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0); rc != 0 {
		return ""
	}
	return windows.UTF16ToString(b[:])
}

func problem(node windows.DEVINST) int {
	var status, code uint32
	rc, _, _ := statusProc.Call(uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&code)), uintptr(node), 0)
	if rc != 0 {
		return -1
	}
	if status&0x400 != 0 {
		return int(code)
	}
	if status&8 != 0 {
		return 0
	}
	return -1
}

type target struct {
	expected Device
	apply    func(windows.DevInfo, *windows.DevInfoData) error
}

// Keep the SetupAPI set open through the operation. The only writable
// node is a freshly enumerated, unique physical HID collection whose
// instance ID, usage, parent and status match the current snapshot.
func collections(change *target) ([]Device, error) {
	set, err := windows.SetupDiGetClassDevsEx(nil, "HID", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return nil, err
	}
	defer set.Close()
	var list []Device
	var infos []*windows.DevInfoData
	for n := 0; ; n++ {
		info, err := set.EnumDeviceInfo(n)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, property := range []windows.SPDRP{windows.SPDRP_HARDWAREID, windows.SPDRP_COMPATIBLEIDS} {
			raw, err := set.DeviceRegistryProperty(info, property)
			if err != nil && !errors.Is(err, windows.ERROR_INVALID_DATA) && !errors.Is(err, windows.ERROR_NOT_FOUND) {
				return nil, err
			}
			switch val := raw.(type) {
			case string:
				ids = append(ids, val)
			case []string:
				ids = append(ids, val...)
			}
		}
		kind := usage(ids)
		if kind == "" {
			continue
		}
		id, err := set.DeviceInstanceID(info)
		if err != nil {
			return nil, err
		}
		parent := parentID(info.DevInst)
		if parent == "" {
			return nil, errors.New("无法确认 HID 父节点")
		}
		list = append(list, Device{Instance: id, Kind: kind, Problem: problem(info.DevInst), Virtual: !usable(id, parent) || slices.ContainsFunc(ids, virtual)})
		infos = append(infos, info)
	}
	if change != nil {
		d := change.expected
		index, state := (Inventory{HID: OK, Devices: list}).PhysicalIndex(d.Kind)
		if state != OK || d.Virtual || !strings.EqualFold(d.Instance, list[index].Instance) || d.Problem != list[index].Problem {
			return nil, ErrChanged
		}
		info := infos[index]
		if !usable(d.Instance, parentID(info.DevInst)) || problem(info.DevInst) != d.Problem {
			return nil, ErrChanged
		}
		return nil, change.apply(set, info)
	}
	return list, nil
}

func persistentChange(set windows.DevInfo, info *windows.DevInfoData, enabled bool) error {
	state := windows.DICS_DISABLE
	if enabled {
		state = windows.DICS_ENABLE
	}
	p := windows.PropChangeParams{
		ClassInstallHeader: *windows.MakeClassInstallHeader(windows.DIF_PROPERTYCHANGE),
		StateChange:        state, Scope: windows.DICS_FLAG_GLOBAL,
	}
	if err := set.SetClassInstallParams(info, &p.ClassInstallHeader, uint32(unsafe.Sizeof(p))); err != nil {
		return err
	}
	runtime.KeepAlive(&p)
	return set.CallClassInstaller(windows.DIF_PROPERTYCHANGE, info)
}

// A caller may use SetupAPI only after saving a recovery record.
func (System) Toggle(ctx context.Context, d Device, enable, persistent bool) (Device, error) {
	if !Elevated() {
		return d, ErrAccess
	}
	if (enable && d.Problem != 22) || (!enable && d.Problem != 0) {
		return d, ErrChanged
	}
	want := 22
	if enable {
		want = 0
	}
	_, err := collections(&target{expected: d, apply: func(set windows.DevInfo, info *windows.DevInfoData) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var actionErr error
		if persistent {
			actionErr = persistentChange(set, info, enable)
		} else {
			proc, flags := disableProc, uintptr(4) // CM_DISABLE_UI_NOT_OK, nonpersistent
			if enable {
				proc, flags = enableProc, 0
			}
			if rc, _, _ := proc.Call(uintptr(info.DevInst), flags); rc != 0 {
				actionErr = fmt.Errorf("CfgMgr32 0x%X", rc)
			}
		}
		// PnP completion is asynchronous. Verify even if the API reported a veto.
		for i := 0; i < 30; i++ {
			if problem(info.DevInst) == want {
				d.Problem = want
				return nil
			}
			if actionErr != nil && i >= 3 {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
		if actionErr != nil {
			return actionErr
		}
		return errors.New("设备状态未确认")
	}})
	return d, err
}
