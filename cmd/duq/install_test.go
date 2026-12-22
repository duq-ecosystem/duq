package main

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
)

// Pipeline: A variable of Duq in the installer's environment reaches no program it starts.
// The programs are those of the installer and of the switch, which build their stack of the host, and those of a
// deployment, which builds its stack and its machine.
func TestAVariableOfDuqInTheInstallersEnvironmentReachesNoProgramItStarts(t *testing.T) {
	t.Parallel()
	var stack compose.Stack
	var machine compose.Machine
	p := program{environ: []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock",
		"DUQ_HTTP_PORT=9999", "DUQ_TELEGRAM_BOT_TOKEN=secret", "COMPOSE_PROFILES=runtime"},
		open: outside{
			stack: func(s compose.Stack) install.Stack {
				stack = s
				return s
			},
			machine: func(m compose.Machine) install.Machine {
				machine = m
				return m
			},
		}}
	want := []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock"}

	p.deployment("/opt/duq")

	for name, got := range map[string][]string{
		"the installer's and the switch's programs": p.host("/opt/duq").Environ,
		"the deployment's stack":                    stack.Environ,
		"the deployment's machine":                  machine.Environ,
	} {
		if !slices.Equal(got, want) {
			t.Errorf("the environment of %s is %q; want %q", name, got, want)
		}
	}
}
