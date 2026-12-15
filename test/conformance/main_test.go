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

// binDir holds the executables of the runtime doubles, each alone in its own directory.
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
	cmd := exec.Command("go", "build", "-o", filepath.Join(binDir, "antigravity", "agy"), "./test/doubles/antigravity")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("build the Antigravity double: %w\n%s", err, out)
	}
	return m.Run(), nil
}
