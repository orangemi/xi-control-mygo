package hardware

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

// Fixed width public Win32 structs for QueryDisplayConfig. Use the source
// name only for an unshared active internal target. In clone mode a single
// GDI source drives several displays and changing its mode affects all.
type pathSource struct {
	Adapter         [2]uint32
	ID, Mode, Flags uint32
}
type pathTarget struct {
	Adapter              [2]uint32
	ID, Mode, Technology uint32
	Other                [7]uint32
}
type displayPath struct {
	Source pathSource
	Target pathTarget
	Flags  uint32
}

func internalSource(paths []displayPath) (pathSource, bool) {
	var src pathSource
	count := 0
	for _, p := range paths {
		switch p.Target.Technology {
		case 6, 11, 13, 0x80000000:
			src = p.Source
			count++
		}
	}
	if count != 1 {
		return src, false
	}
	for _, p := range paths {
		if p.Source.Adapter == src.Adapter && p.Source.ID == src.ID {
			count--
		}
	}
	return src, count == 0
}

func panelName() string {
	var n, m uint32
	rc, _, _ := user32.NewProc("GetDisplayConfigBufferSizes").Call(2, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&m)))
	if rc != 0 || n == 0 || m == 0 {
		return ""
	}
	paths := make([]displayPath, n)
	modes := make([][64]byte, m)
	rc, _, _ = user32.NewProc("QueryDisplayConfig").Call(2, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&paths[0])), uintptr(unsafe.Pointer(&m)), uintptr(unsafe.Pointer(&modes[0])), 0)
	if rc != 0 {
		return ""
	}
	src, ok := internalSource(paths[:n])
	if !ok {
		return ""
	}
	req := struct {
		Type, Size uint32
		Adapter    [2]uint32
		ID         uint32
		Name       [32]uint16
	}{Type: 1, Adapter: src.Adapter, ID: src.ID}
	req.Size = uint32(unsafe.Sizeof(req))
	rc, _, _ = user32.NewProc("DisplayConfigGetDeviceInfo").Call(uintptr(unsafe.Pointer(&req)))
	if rc != 0 {
		return ""
	}
	return windows.UTF16ToString(req.Name[:])
}

type devMode struct {
	Header                          [68]byte
	Size, Extra                     uint16
	Fields                          uint32
	Position                        [8]byte
	Rotation, Fixed                 uint32
	Other                           [76]byte
	Depth, Width, Height, Flags, Hz uint32
	Tail                            [32]byte
}

func enumMode(name *uint16, index uint32) (devMode, bool) {
	var d devMode
	d.Size = uint16(unsafe.Sizeof(d))
	ok, _, _ := user32.NewProc("EnumDisplaySettingsW").Call(uintptr(unsafe.Pointer(name)), uintptr(index), uintptr(unsafe.Pointer(&d)))
	return d, ok != 0
}

func display() Display {
	name := panelName()
	if name == "" {
		return Display{}
	}
	ptr, _ := windows.UTF16PtrFromString(name)
	cur, ok := enumMode(ptr, ^uint32(0))
	if !ok {
		return Display{}
	}
	info := Display{Name: name, Width: int(cur.Width), Height: int(cur.Height), Depth: int(cur.Depth), Hz: int(cur.Hz)}
	for i := uint32(0); ; i++ {
		d, ok := enumMode(ptr, i)
		if !ok {
			break
		}
		if d.Width == cur.Width && d.Height == cur.Height && d.Depth == cur.Depth && d.Rotation == cur.Rotation && d.Flags == cur.Flags && d.Hz > 1 {
			info.Rates = append(info.Rates, int(d.Hz))
		}
	}
	slices.Sort(info.Rates)
	info.Rates = slices.Compact(info.Rates)
	return info
}
func (System) SetRate(before Display, hz int) error {
	if !Elevated() {
		return ErrAccess
	}
	cur := display()
	if cur.Name == "" || cur.Name != before.Name || cur.Width != before.Width || cur.Height != before.Height || cur.Depth != before.Depth || cur.Hz != before.Hz || !slices.Contains(cur.Rates, hz) {
		return ErrChanged
	}
	if hz == cur.Hz {
		return nil
	}
	name, _ := windows.UTF16PtrFromString(cur.Name)
	d, ok := enumMode(name, ^uint32(0))
	if !ok || int(d.Hz) != cur.Hz {
		return ErrChanged
	}
	d.Fields = 0x400000 // DM_DISPLAYFREQUENCY only
	d.Hz = uint32(hz)
	for _, flags := range []uintptr{2, 0} { // CDS_TEST, then apply without registry updates
		if panelName() != cur.Name {
			return ErrChanged
		}
		rc, _, _ := user32.NewProc("ChangeDisplaySettingsExW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&d)), 0, flags, 0)
		if int32(rc) != 0 {
			return fmt.Errorf("刷新率切换失败 (%d)", int32(rc))
		}
	}
	after := display()
	if after.Name != cur.Name || after.Hz != hz || after.Width != cur.Width || after.Height != cur.Height || after.Depth != cur.Depth {
		return ErrChanged
	}
	return nil
}

func (System) SetBrightness(ctx context.Context, before, want int) error {
	if !Elevated() {
		return ErrAccess
	}
	if want < 0 || want > 100 || panelName() == "" {
		return ErrChanged
	}
	const script = `
$items = @(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness | Where-Object Active)
if ($items.Count -ne 1 -or $items[0].CurrentBrightness -ne $old) {throw 'changed'}
$id=$items[0].InstanceName
$target=@(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightnessMethods | Where-Object { $_.InstanceName -eq $id })
if ($target.Count -ne 1){ throw 'ambiguous' }
$null=Invoke-CimMethod -InputObject $target[0] -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]1;Brightness=[byte]$want}
for($i=0;$i -lt 8;$i++){
 Start-Sleep -Milliseconds 150
 $result=Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness | Where-Object { $_.Active -and $_.InstanceName -eq $id }
 if($result -and $result.CurrentBrightness -eq $want){'true';return}
}
'false'
`
	var ok bool
	if query(ctx, fmt.Sprintf("$old=%d; $want=%d\n", before, want)+script, &ok) != OK || !ok {
		return errors.New("内屏亮度回读未确认")
	}
	return nil
}

func (System) ScreenOff() error {
	if !Elevated() {
		return ErrAccess
	}
	// Send SC_MONITORPOWER once. Do not request suspend or touch the power plan.
	rc, _, _ := user32.NewProc("SendMessageTimeoutW").Call(0xffff, 0x112, 0xf170, 2, 2, 1000, 0)
	if rc == 0 {
		return errors.New("熄屏请求未确认")
	}
	return nil
}
