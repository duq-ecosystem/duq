package claude

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

func TestTheCLIRunsWithThePathOfItsConfiguration(t *testing.T) {
	t.Parallel()
	cmd, err := command(t.Context(), adapter.Config{Command: "/runtime/claude", Dir: t.TempDir(), Path: "/runtime/bin"}, "", "-p")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cmd.Env, "PATH=/runtime/bin") {
		t.Errorf("the CLI's environment = %q, want PATH=/runtime/bin", cmd.Env)
	}
}
