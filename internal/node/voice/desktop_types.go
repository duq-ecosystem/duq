package voice

// Desktop controls the native desktop HUD overlay window and system tray.
type Desktop interface {
	SetExpanded(expanded bool)
	SetVisible(visible bool)
	SetStatus(phase string, muted bool)
	Close() error
}

// DesktopCallbacks holds callbacks triggered from the native system tray menu.
type DesktopCallbacks struct {
	OnToggleVisible func()
	OnPushToTalk    func()
	OnToggleMute    func()
}
