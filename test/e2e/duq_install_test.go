package e2e

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq"
)

// exampleLines returns the KEY=value lines of .env.example, in order.
func exampleLines() []string {
	var out []string
	for line := range strings.Lines(duq.EnvExample) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func TestExtraArgumentAfterInstall(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), nil, "install", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
