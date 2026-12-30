package voice

// Desktop controls the native desktop HUD overlay window and system tray.
type Desktop interface {
	SetLayout(expanded, acting bool)
	SetVisible(visible bool)
	SetStatus(phase string, muted bool)
	Drag(start bool, screenX, screenY int)
	Close() error
}

// DesktopCallbacks holds callbacks triggered from the native system tray menu.
type DesktopCallbacks struct {
	OnToggleVisible func()
	OnPushToTalk    func()
	OnToggleMute    func()
}
