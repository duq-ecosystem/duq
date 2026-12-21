package install

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
)

func TestNoRuntimeIsInstalledForAnAdapterWithoutOne(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newConfig(&menu{}, map[string]string{"DUQ_ENGINE": name})
			path, err := c.value(t.Context(), "DUQ_ENGINE_RUNTIME")
			if err != nil || path != noRuntime {
				t.Errorf("DUQ_ENGINE_RUNTIME is %q, %v; want %q without an installation", path, err, noRuntime)
			}
		})
	}
}

func TestTheProfileOfTheStackIsTheEngines(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		want := ""
		if adapter.Runtime {
			want = "runtime"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			existing := map[string]string{"DUQ_ENGINE": name, "COMPOSE_PROFILES": "stale"}
			profiles, err := newConfig(&menu{}, existing).value(t.Context(), "COMPOSE_PROFILES")
			if err != nil || profiles != want {
				t.Errorf("COMPOSE_PROFILES is %q, %v; want %q", profiles, err, want)
			}
		})
	}
}

func TestTheEngineIsAskedInTheServiceThatRunsIt(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		service := "duq"
		if adapter.Runtime {
			service = "engine"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in, err := engineService(name)
			got := loginStatus("/srv/duq", in)
			want := []string{"docker", "compose", "--project-directory", "/srv/duq", "--progress", "quiet",
				"run", "--rm", "-T", service, "login", "--status"}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("the status command is %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestTheStartOfAnEngineWithoutARuntimeRemovesTheRuntimesServiceFirst(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"docker", "compose", "--project-directory", "/srv/duq", "up", "-d", "--wait"}}
		if !adapter.Runtime {
			want = append([][]string{{"docker", "compose", "--project-directory", "/srv/duq",
				"--profile", "runtime", "rm", "--stop", "--force", "engine"}}, want...)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := starting("/srv/duq", name)
			if err != nil || !slices.EqualFunc(got, want, slices.Equal) {
				t.Errorf("the start's commands are %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestACommandOfTheInstallerRunsWithTheEnvironmentOfItsOptions(t *testing.T) {
	t.Parallel()
	for _, environ := range [][]string{{"PATH=/bin", "HOME=/home/owner"}, nil} {
		cmd := command(t.Context(), Options{Dir: "/srv/duq", Environ: environ}, []string{"docker", "compose"})
		if cmd.Env == nil || !slices.Equal(cmd.Env, environ) {
			t.Errorf("the command runs with the environment %q, want %q and nothing inherited", cmd.Env, environ)
		}
	}
	cmd := deployCommand(t.Context(), DeployOptions{Environ: []string{"PATH=/bin"}}, []string{"DUQ_IMAGE=duq:1"}, "duq")
	if want := []string{"PATH=/bin", "DUQ_IMAGE=duq:1"}; !slices.Equal(cmd.Env, want) {
		t.Errorf("the deployment's command runs with the environment %q, want %q", cmd.Env, want)
	}
}
