// Package file keeps what the sign-in of an engine with a runtime hands to Duq in the file credential of the
// engine's directory, beside the runtime's other files.
package file

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// Credentials keeps the secret of the engine whose directory is dir.
type Credentials struct {
	dir string
}

var _ adapter.Credentials = (*Credentials)(nil)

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

// Save keeps the secret in place of the one kept, in a file readable by its owner only.
func (c *Credentials) Save(_ context.Context, secret string) error {
	return atomicfile.Write(c.path(), []byte(secret), 0o600)
}

// Remove removes the kept secret; with none kept it does nothing.
func (c *Credentials) Remove(context.Context) error {
	if err := os.Remove(c.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
