package claude

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

func TestTheCLIRunsWithThePathOfItsConfiguration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd, err := command(t.Context(), adapter.Config{Place: adapter.Place{Command: "/runtime/claude", Dir: dir, Path: "/runtime/bin"}}, "", "-p")
	want := []string{
		"HOME=" + dir,
		"PATH=/runtime/bin",
		"CLAUDE_CONFIG_DIR=" + dir + "/claude",
		"DISABLE_AUTO_COMPACT=1",
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
		"DISABLE_AUTOUPDATER=1",
	}
	if err != nil || !slices.Equal(cmd.Env, want) {
		t.Errorf("command(ctx, cfg, \"\", \"-p\") = Env %q, %v; want %q, nil", cmd.Env, err, want)
	}
}
