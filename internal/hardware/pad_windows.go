package hardware

import (
	"errors"
	"math"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	hidDLL     = windows.NewLazySystemDLL("hid.dll")
	getHIDCaps = hidDLL.NewProc("HidP_GetCaps")
	getRawInfo = user32.NewProc("GetRawInputDeviceInfoW")
)

const hidSuccess = 0x110000

type hidCaps struct {
	Usage, Page, Input, Output, Feature uint16
	Reserved                            [17]uint16
	Nodes, Buttons, Values, Indices     uint16
	Other                               [6]uint16
}
type valueCaps struct {
	Page                                                         uint16
	ReportID, Alias                                              byte
	BitField, Link, LinkUsage, LinkPage                          uint16
	Range, StringRange, DesignRange, Absolute, HasNull, Reserved byte
	Bits, Count                                                  uint16
	Padding                                                      [5]uint16
	Exp, Units                                                   uint32
	Min, Max, PhysicalMin, PhysicalMax                           int32
	Usage, Last                                                  uint16
	Tail                                                         [6]uint16
}
type rawDevice struct {
	Handle uintptr
	Kind   uint32
}
type rawPad struct {
	handle             uintptr
	data               []byte
	size               int
	x, y               valueCaps
	links              []uint16
	pressure, hasCount bool
}

func (p *rawPad) width() int {
	exp := int(p.x.Exp & 15)
	if exp > 7 {
		exp -= 16
	}
	mm := float64(p.x.PhysicalMax-p.x.PhysicalMin) * math.Pow10(exp)
	switch p.x.Units & 15 {
	case 1:
		mm *= 10
	case 3:
		mm *= 25.4
	default:
		return 0
	}
	if mm < 40 || mm > 300 {
		return 0
	}
	return int(math.Round(mm))
}
func rawDescriptor(d Device) (*rawPad, error) {
	if d.Kind != "touchpad" || d.Instance == "" || d.Virtual || d.Problem != 0 {
		return nil, ErrChanged
	}
	var n uint32
	list := user32.NewProc("GetRawInputDeviceList")
	size := unsafe.Sizeof(rawDevice{})

	if rc, _, _ := list.Call(0, uintptr(unsafe.Pointer(&n)), size); rc != 0 || n == 0 || n > 4096 {
		return nil, ErrChanged
	}
	devices := make([]rawDevice, n)
	rc, _, _ := list.Call(uintptr(unsafe.Pointer(&devices[0])), uintptr(unsafe.Pointer(&n)), size)
	if rc > uintptr(len(devices)) {
		return nil, ErrChanged
	}
	prefix := `\\?\` + strings.ReplaceAll(d.Instance, `\`, "#") + "#"
	for _, r := range devices[:rc] {
		if r.Kind != 2 {
			continue
		}
		var name [1024]uint16
		count := uint32(len(name))
		got, _, _ := getRawInfo.Call(r.Handle, 0x20000007, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&count)))
		if got == 0 || got >= uintptr(len(name)) {
			continue
		}
		path := windows.UTF16ToString(name[:])
		if len(path) < len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
			continue
		}
		return describeRaw(r.Handle)
	}
	return nil, errors.New("未找到匹配的触控板输入设备")
}
func describeRaw(handle uintptr) (*rawPad, error) {
	var n uint32
	rc, _, _ := getRawInfo.Call(handle, 0x20000005, 0, uintptr(unsafe.Pointer(&n)))
	if rc != 0 || n == 0 || n > 1<<20 {
		return nil, ErrChanged
	}
	p := &rawPad{handle: handle, data: make([]byte, n)}
	rc, _, _ = getRawInfo.Call(handle, 0x20000005, uintptr(unsafe.Pointer(&p.data[0])), uintptr(unsafe.Pointer(&n)))
	if rc != uintptr(len(p.data)) {
		return nil, ErrChanged
	}
	var caps hidCaps
	rc, _, _ = getHIDCaps.Call(uintptr(unsafe.Pointer(&p.data[0])), uintptr(unsafe.Pointer(&caps)))
	if rc != hidSuccess || caps.Page != 13 || caps.Usage != 5 || caps.Values == 0 || caps.Values > 512 {
		return nil, ErrChanged
	}
	p.size = int(caps.Input)
	vals := make([]valueCaps, caps.Values)
	rc, _, _ = hidDLL.NewProc("HidP_GetValueCaps").Call(0, uintptr(unsafe.Pointer(&vals[0])), uintptr(unsafe.Pointer(&caps.Values)), uintptr(unsafe.Pointer(&p.data[0])))
	if rc != hidSuccess {
		return nil, ErrChanged
	}
	for _, v := range vals[:caps.Values] {
		if v.Page == 13 && v.Usage == 0x54 {
			p.hasCount = true
		}
		if v.Page == 13 && v.Usage == 0x30 && v.Max > 500 {
			p.pressure = true
		}
		if v.Page != 1 || v.Link == 0 || v.Max <= v.Min {
			continue
		}
		if v.Usage == 0x30 {
			p.x = v
			p.links = append(p.links, v.Link)
		}
		if v.Usage == 0x31 {
			p.y = v
		}
	}
	if len(p.links) == 0 || len(p.links) > 16 || p.y.Max <= p.y.Min {
		return nil, ErrChanged
	}
	return p, nil
}

// Only accept a BLTP7853 sibling of the already selected physical
// touchpad. The other vendor collection is a different controller.
func vendorPath(d Device) (string, error) {
	if d.Kind != "touchpad" || d.Virtual || d.Problem != 0 || !strings.HasPrefix(strings.ToUpper(d.Instance), `HID\BLTP7853&COL`) {
		return "", ErrChanged
	}
	set, err := windows.SetupDiGetClassDevsEx(nil, "HID", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return "", err
	}
	defer set.Close()
	var guid windows.GUID
	hidDLL.NewProc("HidD_GetHidGuid").Call(uintptr(unsafe.Pointer(&guid)))
	parents := map[string]string{}
	var parent string
	for i := 0; ; i++ {
		item, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			return "", err
		}
		id, err := set.DeviceInstanceID(item)
		if err != nil || !strings.HasPrefix(strings.ToUpper(id), `HID\BLTP7853&COL`) || problem(item.DevInst) != 0 {
			continue
		}
		owner := parentID(item.DevInst)
		if !usable(id, owner) {
			continue
		}
		if strings.EqualFold(id, d.Instance) {
			parent = owner
		} else {
			parents[id] = owner
		}
	}
	var path string
	for id, owner := range parents {
		if owner != parent || parent == "" {
			continue
		}
		paths, err := windows.CM_Get_Device_Interface_List(id, &guid, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
		if err != nil {
			return "", err
		}
		for _, candidate := range paths {
			h, err := openHID(candidate, 0)
			if err != nil {
				continue
			}
			valid := forceChannel(h)
			windows.CloseHandle(h)
			if valid {
				if path != "" {
					return "", ErrChanged
				}
				path = candidate
			}
		}
	}
	if path == "" {
		return "", ErrChanged
	}
	return path, nil
}
func openHID(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}
func forceChannel(h windows.Handle) bool {
	var pp uintptr
	ok, _, _ := hidDLL.NewProc("HidD_GetPreparsedData").Call(uintptr(h), uintptr(unsafe.Pointer(&pp)))
	if byte(ok) == 0 || pp == 0 {
		return false
	}
	defer hidDLL.NewProc("HidD_FreePreparsedData").Call(pp)
	var caps hidCaps
	result, _, _ := getHIDCaps.Call(pp, uintptr(unsafe.Pointer(&caps)))
	return result == hidSuccess && caps.Page == 0xff01 && caps.Input == 33 && caps.Output == 33
}
func detectPad(d Device, info *PadInfo) {
	if p, err := rawDescriptor(d); err == nil {
		info.Raw = true
		info.WidthMM = p.width()
		info.Pressure = p.pressure
	}
	_, err := vendorPath(d)
	info.Haptic = err == nil
}
