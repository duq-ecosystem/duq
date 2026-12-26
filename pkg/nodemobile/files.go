package nodemobile

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/node/host"
)

type scopedFiles struct {
	root  string
	inner host.LocalFiles
}

// NewFiles returns a FileStore backed by host.LocalFiles, resolving relative paths under root when non-empty.
func NewFiles(root string) node.FileStore {
	cleanRoot := strings.TrimSpace(root)
	if cleanRoot != "" {
		cleanRoot = filepath.Clean(cleanRoot)
	}
	return scopedFiles{root: cleanRoot}
}

func (f scopedFiles) resolve(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("path %q must not be empty", path)
	}
	if filepath.IsAbs(trimmed) || f.root == "" {
		return filepath.Clean(trimmed), nil
	}
	joined := filepath.Clean(filepath.Join(f.root, trimmed))
	rel, err := filepath.Rel(f.root, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes root %q", path, f.root)
	}
	return joined, nil
}

func (f scopedFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	target, err := f.resolve(path)
	if err != nil {
		return nil, 0, 0, err
	}
	return f.inner.OpenRead(target)
}

func (f scopedFiles) StatPartial(path string) (int64, bool, error) {
	target, err := f.resolve(path)
	if err != nil {
		return 0, false, err
	}
	return f.inner.StatPartial(target)
}

func (f scopedFiles) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (node.AtomicWriter, error) {
	target, err := f.resolve(path)
	if err != nil {
		return nil, err
	}
	w, err := f.inner.OpenWrite(target, mode, overwrite, offset)
	if err != nil {
		return nil, err
	}
	return w, nil
}
