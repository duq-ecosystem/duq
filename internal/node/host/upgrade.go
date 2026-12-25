package host

import (
	"os"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
)

// ReplaceExecutable atomically replaces the executable file at path, preserving executable permissions.
func ReplaceExecutable(path string) func([]byte) error {
	return func(data []byte) error {
		return atomicfile.Write(path, data, 0o755)
	}
}

// DefaultUserUnitDir returns the systemd --user unit directory from XDG_CONFIG_HOME or HOME.
func DefaultUserUnitDir(lookup func(string) (string, bool)) string {
	if xdg, ok := lookup("XDG_CONFIG_HOME"); ok && xdg != "" {
		return xdg + "/systemd/user"
	}
	if home, ok := lookup("HOME"); ok && home != "" {
		return home + "/.config/systemd/user"
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return dir + "/systemd/user"
	}
	return ".config/systemd/user"
}
