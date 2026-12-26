//go:build !linux || !cgo

package voice

// OpenDesktop returns nil on non-Linux or non-CGO builds.
func OpenDesktop(func(string) (string, bool), string, DesktopCallbacks) Desktop {
	return nil
}
