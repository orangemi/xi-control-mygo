package hardware

type DesktopUser struct {
	Roaming, Programs, SID string
	DifferentUser          bool
	Light                  *bool
}

type DesktopAction string

const (
	Inspect        DesktopAction = "inspect"
	Repair         DesktopAction = "repair"
	AddLogin       DesktopAction = "addLogin"
	RemoveLogin    DesktopAction = "removeLogin"
	AddShortcut    DesktopAction = "addShortcut"
	RemoveShortcut DesktopAction = "removeShortcut"
)

type DesktopState struct {
	Login, Shortcut                 bool
	LoginConflict, ShortcutConflict bool
	LoginFailed, ShortcutFailed     bool
}
