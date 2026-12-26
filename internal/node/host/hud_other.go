//go:build !windows

package host

// OpenWindowsDesktop returns nil on non-Windows platforms.
func OpenWindowsDesktop(func(string) (string, bool), string, func(string)) HudDesktop {
	return nil
}
