package hardware

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var power = windows.NewLazySystemDLL("powrprof.dll")
var overlays = map[string]string{
	"最佳能效": "{961CC777-2547-4F9D-8174-7D86181B8A7A}",
	"平衡":   "{00000000-0000-0000-0000-000000000000}",
	"最佳性能": "{DED574B5-45A0-4F42-8737-46345C09C238}",
}

const (
	buttons         = "{4F971E89-EEBD-4455-A8DE-9E59040E7347}"
	lidSetting      = "{5CA83367-6E45-459F-A27B-476B1D01C936}"
	video           = "{7516B95F-F776-4464-8C53-06167F40CC99}"
	adaptiveSetting = "{FBD9AA66-9553-4097-BA44-ED6E9D65EAB8}"
)

func activeScheme() string {
	var p *windows.GUID
	rc, _, _ := power.NewProc("PowerGetActiveScheme").Call(0, uintptr(unsafe.Pointer(&p)))
	if rc != 0 || p == nil {
		return ""
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(p)))
	return strings.ToUpper(p.String())
}
func readIndex(plan, group, setting string, ac bool) *int {
	scheme, err := windows.GUIDFromString(plan)
	if err != nil {
		return nil
	}
	sub, _ := windows.GUIDFromString(group)
	key, _ := windows.GUIDFromString(setting)
	var v uint32
	fn := "PowerReadDCValueIndex"
	if ac {
		fn = "PowerReadACValueIndex"
	}
	rc, _, _ := power.NewProc(fn).Call(0, uintptr(unsafe.Pointer(&scheme)), uintptr(unsafe.Pointer(&sub)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v)))
	if rc != 0 {
		return nil
	}
	out := int(v)
	return &out
}
func deviceService() string {
	handle, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "unknown"
	}
	defer windows.CloseServiceHandle(handle)
	name, _ := windows.UTF16PtrFromString("MiDeviceService")
	h, err := windows.OpenService(handle, name, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return "missing"
	}
	if err != nil {
		return "unknown"
	}
	service := mgr.Service{Handle: h}
	defer service.Close()
	state, err := service.Query()
	if err != nil {
		return "unknown"
	}
	if state.State == svc.Stopped {
		return "stopped"
	}
	return "running"
}
func policy(ac *bool) Policy {
	p := Policy{Scheme: activeScheme(), Service: deviceService()}
	p.LidAC = readIndex(p.Scheme, buttons, lidSetting, true)
	if ac != nil {
		if v := readIndex(p.Scheme, video, adaptiveSetting, *ac); v != nil {
			on := *v != 0
			p.Adaptive = &on
		}
	}
	get := power.NewProc("PowerGetActualOverlayScheme")
	if get.Find() == nil {
		var id windows.GUID
		if rc, _, _ := get.Call(uintptr(unsafe.Pointer(&id))); rc == 0 {
			for mode, guid := range overlays {
				if strings.EqualFold(guid, id.String()) {
					p.Overlay = mode
				}
			}
		}
	}
	return p
}
func samePower(ac bool) bool {
	var data [12]byte
	rc, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&data[0])))
	return rc != 0 && data[0] <= 1 && (data[0] == 1) == ac
}
func (System) SetOverlay(ac bool, before Policy, mode string) error {
	if !Elevated() {
		return ErrAccess
	}
	actual := policy(&ac)
	if actual.Scheme != BalancedPlan || actual.Service == "running" || actual.Service == "unknown" || actual.Overlay == "" || actual.Overlay != before.Overlay || !samePower(ac) {
		return ErrChanged
	}
	set := power.NewProc("PowerSetActiveOverlayScheme")
	id, err := windows.GUIDFromString(overlays[mode])
	if err != nil || set.Find() != nil {
		return errors.New("Windows 电源模式不可用")
	}
	if rc, _, _ := set.Call(uintptr(unsafe.Pointer(&id))); rc != 0 || policy(&ac).Overlay != mode {
		return errors.New("Windows 电源模式回读未确认")
	}
	return nil
}

func (System) SetLid(plan string, before, want int) error {
	if !Elevated() {
		return ErrAccess
	}
	scheme, err := windows.GUIDFromString(plan)
	if err != nil || want < 0 || want > 3 || (want == 0 && plan != activeScheme()) {
		return ErrChanged
	}
	current := readIndex(plan, buttons, lidSetting, true)
	if current == nil || *current != before {
		return ErrChanged
	}
	sub, _ := windows.GUIDFromString(buttons)
	key, _ := windows.GUIDFromString(lidSetting)
	rc, _, _ := power.NewProc("PowerWriteACValueIndex").Call(0, uintptr(unsafe.Pointer(&scheme)), uintptr(unsafe.Pointer(&sub)), uintptr(unsafe.Pointer(&key)), uintptr(want))
	if rc != 0 {
		return fmt.Errorf("接电合盖策略写入失败 (%d)", rc)
	}
	if plan == activeScheme() {
		rc, _, _ = power.NewProc("PowerSetActiveScheme").Call(0, uintptr(unsafe.Pointer(&scheme)))
		if rc != 0 {
			return fmt.Errorf("%w (%d)", ErrLidApplied, rc)
		}
	}
	if value := readIndex(plan, buttons, lidSetting, true); value == nil || *value != want {
		return ErrLidApplied
	}
	return nil
}

func ReadLid(plan string) *int { return readIndex(plan, buttons, lidSetting, true) }

func PlayAlert(path string) error {
	if path == "" {
		user32.NewProc("MessageBeep").Call(0x40)
		return nil
	}
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || !strings.EqualFold(filepath.Ext(path), ".wav") {
		return errors.New("请选择本地 PCM WAV 文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	var hdr [24]byte
	if n, _ := file.Read(hdr[:]); n != 24 || string(hdr[:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" || string(hdr[12:16]) != "fmt " || hdr[20] != 1 || hdr[21] != 0 {
		return errors.New("需要未压缩的 PCM WAV 文件")
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	ok, _, _ := windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW").Call(uintptr(unsafe.Pointer(ptr)), 0, 0x20003)
	if ok == 0 {
		return errors.New("无法播放提示音")
	}
	return nil
}
