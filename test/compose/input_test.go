package compose

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	installcompose "github.com/duq-ecosystem/duq/internal/install/compose"
)

// Pipeline: A command of the stack reads nothing of the installer's input.
// The installer's input holds a Compose file, and the command is one that reads its Compose file from the standard
// input: it finds none.
func TestACommandOfTheStackReadsNothingOfTheInstallersInput(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	stack := installcompose.Stack{
		Host: installcompose.Host{Dir: t.TempDir(), Environ: os.Environ(), Out: io.Discard, Err: io.Discard},
		In:   strings.NewReader("services: {answer: {image: answer}}\n"),
	}

	err := stack.Compose(t.Context(), "", []string{"--file", "-", "config"}, &stdout, &stderr)

	if err == nil || !strings.Contains(stderr.String(), "empty compose file") {
		t.Errorf("Compose of a file on the standard input = %v, printing %q and %q; want the failure of an empty file: the installer's input is not the command's",
			err, stdout.String(), stderr.String())
	}
}
