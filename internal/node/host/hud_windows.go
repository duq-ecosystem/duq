//go:build windows

package host

// OpenWindowsDesktop starts the Windows HUD when available, or returns nil when disabled.
func OpenWindowsDesktop(func(string) (string, bool), string, HudActions, func()) HudDesktop {
	return nil
}
