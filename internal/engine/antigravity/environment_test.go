package antigravity

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestTheRuntimesCommandHoldsThreeVariables(t *testing.T) {
	t.Parallel()
	cmd := command(t.Context(), engine.Config{Command: "/opt/agy", Dir: "/var/lib/engine"}, "acp")
	want := []string{"HOME=/var/lib/engine", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1", "AGY_CLI_AUTO_COMPACT_OVERRIDE=100%"}
	if !slices.Equal(cmd.Env, want) {
		t.Errorf("the runtime's environment is %q, want %q", cmd.Env, want)
	}
}
