package programs_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/programs"
)

// Pipeline: An error of several lines is told on one line.
func TestAnErrorOfSeveralLinesIsToldOnOneLine(t *testing.T) {
	t.Parallel()
	var stderr strings.Builder
	programs.TellError(&stderr, "duq-node", errors.New("connection refused\n\tdial tcp: no route"))
	if want := "duq-node: connection refused dial tcp: no route\n"; stderr.String() != want {
		t.Errorf("the standard error is %q; want %q", stderr.String(), want)
	}
}
