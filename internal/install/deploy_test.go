package install_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// release is the release of a deployment in memory: it records the images it pulled.
type release struct {
	pulled []string
}

func (r *release) Pull(_ context.Context, image string) error {
	r.pulled = append(r.pulled, image)
	return nil
}

func (*release) CopyProgram(context.Context, string, string) error { return nil }

func (*release) Program(context.Context, []string, io.Writer, io.Writer, string, ...string) error {
	return nil
}

func (*release) Version(context.Context, string) (string, error) { return "", nil }

func TestADeploymentRefusesAnImageWithoutATag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeEnv(t, dir, with(installation(provider), "DUQ_IMAGE", "registry.example:5000/duq"))
	r := &release{}
	err := install.Deploy(t.Context(), install.DeployOptions{Dir: dir, Out: io.Discard, Err: io.Discard, Release: r},
		strings.Repeat("a", 40))
	if err == nil || !strings.Contains(err.Error(), "DUQ_IMAGE") {
		t.Errorf("Deploy returned %v, want an error that names DUQ_IMAGE", err)
	}
	if len(r.pulled) != 0 {
		t.Errorf("pulled %q, want nothing", r.pulled)
	}
}
