package host

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// LocalFiles provides streaming local file read and atomic write access on the host machine.
type LocalFiles struct{}

// AtomicFileWriter streams bytes into a sibling temporary file and atomically renames it into place on Commit.
type AtomicFileWriter struct {
	file   *os.File
	tmp    string
	target string
	mode   fs.FileMode
	closed bool
}

// OpenRead opens the regular file at path for streaming reads and returns its size and permission bits.
func (LocalFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return nil, 0, 0, fmt.Errorf("path %q must be absolute", path)
	}
	f, err := os.Open(clean) //nolint:gosec // G304: owner-approved absolute path on host node.
	if err != nil {
		return nil, 0, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close() //nolint:errcheck // best-effort close after stat failure.
		return nil, 0, 0, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close() //nolint:errcheck // best-effort close for non-regular file.
		return nil, 0, 0, fmt.Errorf("%q is not a regular file", clean)
	}
	return f, info.Size(), uint32(info.Mode().Perm()), nil
}

// OpenWrite prepares an atomic streaming write to path, creating parent directories as needed.
func (LocalFiles) OpenWrite(path string, mode uint32, overwrite bool) (*AtomicFileWriter, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return nil, fmt.Errorf("path %q must be absolute", path)
	}
	if !overwrite {
		if _, err := os.Stat(clean); err == nil {
			return nil, fmt.Errorf("destination %q already exists (set overwrite=true to replace)", clean)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	dir := filepath.Dir(clean)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, ".duq-transfer-*")
	if err != nil {
		return nil, err
	}
	perm := fs.FileMode(mode) & fs.ModePerm
	if perm == 0 {
		perm = 0o600
	}
	return &AtomicFileWriter{
		file:   tmp,
		tmp:    tmp.Name(),
		target: clean,
		mode:   perm,
	}, nil
}

// Write writes a chunk directly to the temporary file.
func (w *AtomicFileWriter) Write(p []byte) (int, error) {
	return w.file.Write(p)
}

// Commit syncs, chmods, closes, and atomically renames the temporary file to the target path.
func (w *AtomicFileWriter) Commit() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if err := w.file.Sync(); err != nil {
		return errors.Join(err, w.file.Close(), os.Remove(w.tmp))
	}
	if err := w.file.Chmod(w.mode); err != nil {
		return errors.Join(err, w.file.Close(), os.Remove(w.tmp))
	}
	if err := w.file.Close(); err != nil {
		return errors.Join(err, os.Remove(w.tmp))
	}
	if err := os.Rename(w.tmp, w.target); err != nil {
		return errors.Join(err, os.Remove(w.tmp))
	}
	return nil
}

// Abort closes and removes the temporary file.
func (w *AtomicFileWriter) Abort() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return errors.Join(w.file.Close(), os.Remove(w.tmp))
}
