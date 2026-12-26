package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
)

func removeBestEffort(path string) {
	if err := os.Remove(path); err != nil {
		return
	}
}

// ReplaceExecutable atomically replaces the executable file at path, moving any running binary aside to a unique
// path+".old.<timestamp>" first so Windows allows swapping the active .exe even when an earlier .old.* is locked.
func ReplaceExecutable(path string) func([]byte) error {
	return func(data []byte) error {
		nextPath := path + ".new"
		if err := atomicfile.Write(nextPath, data, 0o755); err != nil {
			return err
		}
		oldPath := fmt.Sprintf("%s.old.%d", path, time.Now().UnixNano())
		movedOld := false
		if _, err := os.Stat(path); err == nil {
			if err := os.Rename(path, oldPath); err != nil {
				removeBestEffort(nextPath)
				return err
			}
			movedOld = true
		}
		if err := os.Rename(nextPath, path); err != nil {
			removeBestEffort(nextPath)
			if movedOld {
				return errors.Join(err, os.Rename(oldPath, path))
			}
			return err
		}
		removeBestEffort(oldPath)
		return nil
	}
}

// CleanOldExecutable removes leftover .old and .old.* executables left by prior Windows self-upgrades.
func CleanOldExecutable(path string) {
	if path == "" {
		return
	}
	removeBestEffort(path + ".old")
	matches, err := filepath.Glob(path + ".old.*")
	if err != nil {
		return
	}
	for _, m := range matches {
		removeBestEffort(m)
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
