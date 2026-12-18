// Package file keeps what the sign-in of an engine with a runtime hands to Duq in the file credential of the
// engine's directory, beside the runtime's other files.
package file

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Credentials keeps the secret of the engine whose directory is dir.
type Credentials struct {
	dir string
}

var _ engine.Credentials = (*Credentials)(nil)

// New returns the credentials kept in the directory dir.
func New(dir string) *Credentials {
	return &Credentials{dir: dir}
}

func (c *Credentials) path() string { return filepath.Join(c.dir, "credential") }

// Load returns the kept secret and whether there is one.
func (c *Credentials) Load(context.Context) (string, bool, error) {
	secret, err := os.ReadFile(c.path())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return string(secret), true, nil
}

// Save keeps the secret in place of the one kept: it writes a temporary file of the directory, readable by its owner
// only, and renames it over the file. A Save that fails leaves no temporary file.
func (c *Credentials) Save(_ context.Context, secret string) error {
	tmp, err := os.CreateTemp(c.dir, "credential-")
	if err != nil {
		return err
	}
	if err := errors.Join(write(tmp, secret), tmp.Close()); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), c.path()); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

func write(f *os.File, text string) error {
	_, err := f.WriteString(text)
	return err
}

// Remove removes the kept secret; with none kept it does nothing.
func (c *Credentials) Remove(context.Context) error {
	if err := os.Remove(c.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
