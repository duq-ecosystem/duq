package host

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// LocalFiles provides streaming local file read and resumable atomic write access on the host machine.
type LocalFiles struct{}

// AtomicFileWriter streams bytes into a deterministic sibling .duqpart file and atomically renames it on Commit.
// On transient failure, Pause syncs and keeps the .duqpart file so a subsequent attempt resumes from its offset.
type AtomicFileWriter struct {
	file   *os.File
	part   string
	target string
	mode   fs.FileMode
	offset int64
	closed bool
}

func partialFilePath(cleanTarget string) string {
	return filepath.Join(filepath.Dir(cleanTarget), "."+filepath.Base(cleanTarget)+".duqpart")
}

// OpenRead opens the regular file at path for streaming reads and returns its size and permission bits.
func (LocalFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return nil, 0, 0, fmt.Errorf("path %q must be absolute", path)
	}
	f, err := os.Open(clean)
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

// StatPartial returns the byte count of an existing .duqpart file for path, if present.
func (LocalFiles) StatPartial(path string) (int64, bool, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return 0, false, fmt.Errorf("path %q must be absolute", path)
	}
	info, err := os.Stat(partialFilePath(clean))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !info.Mode().IsRegular() {
		return 0, false, fmt.Errorf("partial path for %q is not a regular file", clean)
	}
	return info.Size(), true, nil
}

// OpenWrite prepares a resumable atomic streaming write to path starting at offset.
func (LocalFiles) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (*AtomicFileWriter, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return nil, fmt.Errorf("path %q must be absolute", path)
	}
	if offset < 0 {
		return nil, fmt.Errorf("offset %d must be non-negative", offset)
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
	part := partialFilePath(clean)
	f, err := openPartFile(part, offset)
	if err != nil {
		return nil, err
	}
	perm := fs.FileMode(mode) & fs.ModePerm
	if perm == 0 {
		perm = 0o600
	}
	return &AtomicFileWriter{
		file:   f,
		part:   part,
		target: clean,
		mode:   perm,
		offset: offset,
	}, nil
}

func openPartFile(part string, offset int64) (*os.File, error) {
	if offset == 0 {
		return os.OpenFile(part, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600) //nolint:gosec // G304: path validated absolute by caller.
	}
	f, err := os.OpenFile(part, os.O_RDWR, 0o600) //nolint:gosec // G304: path validated absolute by caller.
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close() //nolint:errcheck // best-effort close after stat failure.
		return nil, err
	}
	if info.Size() < offset {
		_ = f.Close() //nolint:errcheck // best-effort close after size mismatch.
		return nil, fmt.Errorf("partial file has %d bytes, cannot resume at offset %d", info.Size(), offset)
	}
	if info.Size() > offset {
		if err := f.Truncate(offset); err != nil {
			_ = f.Close() //nolint:errcheck // best-effort close after truncate failure.
			return nil, err
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		_ = f.Close() //nolint:errcheck // best-effort close after seek failure.
		return nil, err
	}
	return f, nil
}

// HashPrefix streams the already-written prefix [0..offset) into dst and restores the write cursor to offset.
func (w *AtomicFileWriter) HashPrefix(dst io.Writer) (int64, error) {
	if w.offset == 0 {
		return 0, nil
	}
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.CopyN(dst, w.file, w.offset)
	if err != nil {
		return n, err
	}
	if _, err := w.file.Seek(w.offset, io.SeekStart); err != nil {
		return n, err
	}
	return n, nil
}

// Write writes a chunk directly to the partial file.
func (w *AtomicFileWriter) Write(p []byte) (int, error) {
	return w.file.Write(p)
}

// Commit syncs, chmods, closes, and atomically renames the partial file to the target path.
func (w *AtomicFileWriter) Commit() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if err := w.file.Sync(); err != nil {
		return errors.Join(err, w.file.Close(), os.Remove(w.part))
	}
	if err := w.file.Chmod(w.mode); err != nil {
		return errors.Join(err, w.file.Close(), os.Remove(w.part))
	}
	if err := w.file.Close(); err != nil {
		return errors.Join(err, os.Remove(w.part))
	}
	if err := os.Rename(w.part, w.target); err != nil {
		return errors.Join(err, os.Remove(w.part))
	}
	return nil
}

// Pause syncs and closes the partial file without removing it so the next attempt resumes from disk.
func (w *AtomicFileWriter) Pause() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return errors.Join(w.file.Sync(), w.file.Close())
}

// Abort closes and removes the partial file.
func (w *AtomicFileWriter) Abort() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return errors.Join(w.file.Close(), os.Remove(w.part))
}
