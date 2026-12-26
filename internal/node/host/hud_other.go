//go:build !windows

package host

// OpenWindowsDesktop returns nil on non-Windows platforms.
func OpenWindowsDesktop(func(string) (string, bool), string, HudActions, func()) HudDesktop {
	return nil
}
