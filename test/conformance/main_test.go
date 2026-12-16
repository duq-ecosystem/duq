// Package conformance holds the conformance suites of the ports with more than one possible adapter (A-13): every
// scenario runs once per adapter, each adapter against the double of its outermost boundary (A-14). No test names an
// adapter.
package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// binDir holds the executables of the doubles of the runtimes and of the providers, each alone in its own directory.
var binDir string

func TestMain(m *testing.M) {
	code, err := setUp(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func setUp(m *testing.M) (int, error) {
	dir, err := os.MkdirTemp("", "duq-conformance-")
	if err != nil {
		return 0, err
	}
	binDir = dir
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintln(os.Stderr, "conformance: remove build directory:", err)
		}
	}()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return 0, err
	}
	for _, double := range []struct{ path, pkg string }{
		{filepath.Join(binDir, "antigravity", "agy"), "./test/doubles/antigravity"},
		{filepath.Join(binDir, "chatapi", "chatapi"), "./test/doubles/chatapi"},
		{filepath.Join(binDir, "claude", "claude"), "./test/doubles/claude"},
	} {
		cmd := exec.Command("go", "build", "-o", double.path, double.pkg)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			return 0, fmt.Errorf("build %s: %w\n%s", double.pkg, err, out)
		}
	}
	return m.Run(), nil
}
