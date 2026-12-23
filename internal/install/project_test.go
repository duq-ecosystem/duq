package install_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
)

// Pipeline: A new installation under a taken project name is refused before a question.
func TestANewInstallationUnderATakenProjectNameIsRefusedBeforeAQuestion(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	o, s := installer(t, nil, map[string]string{}, "", &out)
	s.projects = []string{"other", "duq"}

	err := install.Run(t.Context(), o)

	if err == nil || !strings.Contains(err.Error(), "COMPOSE_PROJECT_NAME") || !strings.Contains(err.Error(), "the Compose project duq already exists") || !strings.Contains(err.Error(), "without its .env the keys of its installation are lost") {
		t.Errorf("Run = %v; want an error that names COMPOSE_PROJECT_NAME, the Compose project duq and the keys lost without .env", err)
	}
	if out.String() != "" {
		t.Errorf("Run printed %q; want no question", out.String())
	}
	if _, err := os.Stat(filepath.Join(o.Dir, ".env")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat of .env after Run = %v; want %v", err, fs.ErrNotExist)
	}
	if want := []call{{kind: "compose", args: "ls --all --quiet"}}; !slices.Equal(s.calls, want) {
		t.Errorf("the stack was asked %+v; want %+v", s.calls, want)
	}
}

// Pipeline: A new installation under a free project name is installed.
// Pipeline: A name that only begins like a project's is free.
func TestANewInstallationUnderAFreeProjectNameIsInstalled(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		projects []string
		env      map[string]string
		want     string
	}{
		{name: "another name", projects: []string{"duq"}, env: map[string]string{"COMPOSE_PROJECT_NAME": "duq2"}, want: "duq2"},
		{name: "a name that only begins like a project's", projects: []string{"duq-old"}, env: map[string]string{}, want: "duq"},
	} {
		c.env["DUQ_ENGINE"], c.env["DUQ_DEFAULT_CHANNEL"] = provider, chat
		o, s := installer(t, nil, c.env, "\n", &strings.Builder{})
		s.projects = c.projects
		if err := install.Run(t.Context(), o); err != nil {
			t.Fatalf("Run with %s = %v; want nil", c.name, err)
		}
		if got := env(t, o.Dir)["COMPOSE_PROJECT_NAME"]; got != c.want {
			t.Errorf("COMPOSE_PROJECT_NAME after Run with %s is %q; want %q", c.name, got, c.want)
		}
	}
}

// Pipeline: An installation that holds its configuration does not read the projects.
func TestAnInstallationThatHoldsItsConfigurationDoesNotReadTheProjects(t *testing.T) {
	t.Parallel()
	o, s := installer(t, installation(provider), map[string]string{}, "", &strings.Builder{})
	s.projects = []string{installation(provider)["COMPOSE_PROJECT_NAME"]}

	if err := install.Run(t.Context(), o); err != nil {
		t.Fatalf("Run = %v; want nil", err)
	}
	if slices.ContainsFunc(s.calls, func(c call) bool { return strings.HasPrefix(c.args, "ls") }) {
		t.Errorf("the stack was asked %+v; want no ls", s.calls)
	}
}
