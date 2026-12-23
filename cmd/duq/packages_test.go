package main

import (
	"strings"
	"testing"

	"google.golang.org/grpc/test/bufconn"
)

// packagesEnvironment is a valid configuration of duq packages that runs no package.
func packagesEnvironment(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{"DUQ_PACKAGES_GRPC_ADDR": ":9092", "DUQ_PACKAGES_DIR": t.TempDir(), "PATH": "/nonexistent"}
}

// Pipeline: A wrong variable of the packages stops the program.
func TestPackagesNamesAVariableItCannotRunWith(t *testing.T) {
	t.Parallel()
	valid := packagesEnvironment(t)
	for name, tc := range map[string]struct {
		named string
		env   map[string]string
	}{
		"no_address":           {named: "DUQ_PACKAGES_GRPC_ADDR", env: without(valid, "DUQ_PACKAGES_GRPC_ADDR")},
		"no_directory":         {named: "DUQ_PACKAGES_DIR", env: without(valid, "DUQ_PACKAGES_DIR")},
		"a_relative_directory": {named: "DUQ_PACKAGES_DIR", env: with(valid, "DUQ_PACKAGES_DIR", "work")},
		"no_path":              {named: "PATH", env: without(valid, "PATH")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if r := runCore(t, "rev", tc.env, "packages"); r.code != 1 || !strings.Contains(told(r), tc.named) {
				t.Errorf("duq packages left %+v; want 1 and one line of duq: naming %s", r, tc.named)
			}
		})
	}
}

func TestPackagesHealthcheckOfAServingService(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	open := servedOn(t, lis)
	served := make(chan int, 1)
	serving := coreProgram(t, open, "", "rev", packagesEnvironment(t))
	go func() { served <- run(serving, []string{"packages"}) }()

	r := runCoreWith(t, open, "rev", map[string]string{"DUQ_PACKAGES_GRPC_ADDR": ":9092"}, "packages", "healthcheck")

	if err := lis.Close(); err != nil {
		t.Error(err)
	}
	if code, stderr := <-served, read(t, serving.err.Name()); code != 1 || stderr != "duq: closed\n" {
		t.Errorf("duq packages exited with %d, stderr %q; want 1 and the end of its listener", code, stderr)
	}
	if r.code != 0 || r.stderr != "" {
		t.Errorf("duq packages healthcheck exited with %d, stderr %q; want 0 and nothing", r.code, r.stderr)
	}
}

func TestPackagesHealthcheckOfAServiceThatDoesNotServe(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, servedOn(t, lis), "rev", map[string]string{"DUQ_PACKAGES_GRPC_ADDR": ":9092"}, "packages", "healthcheck")
	if r.code != 1 || !strings.Contains(told(r), "Unavailable") {
		t.Errorf("duq packages healthcheck of a closed listener left %+v; want 1 and one line of duq: naming Unavailable", r)
	}
}
