package antigravity

import (
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// TestTheRuntimesCommandHoldsThreeVariables shows that none of the variables of the process that builds the command,
// Duq's among them, reach the runtime.
func TestTheRuntimesCommandHoldsThreeVariables(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	cmd := command(t.Context(), adapter.Config{Place: adapter.Place{Command: "/runtime/agy", Dir: dir}}, "acp")

	want := []string{
		"HOME=" + dir,
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"AGY_CLI_AUTO_COMPACT_OVERRIDE=100%",
	}
	if !reflect.DeepEqual(cmd.Env, want) {
		t.Errorf("command(ctx, cfg, \"acp\").Env = %q; want %q", cmd.Env, want)
	}
}
