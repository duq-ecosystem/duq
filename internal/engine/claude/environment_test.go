package claude

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

func TestTheCLIRunsWithThePathOfItsConfiguration(t *testing.T) {
	t.Parallel()
	cmd := command(t.Context(), adapter.Config{Place: adapter.Place{Command: "/runtime/claude", Dir: "/d", Path: "/runtime/bin"}}, "", "-p")
	if !slices.Contains(cmd.Env, "PATH=/runtime/bin") {
		t.Errorf("the CLI's environment = %q, want PATH=/runtime/bin", cmd.Env)
	}
}
