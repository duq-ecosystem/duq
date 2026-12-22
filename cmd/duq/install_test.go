package main

import (
	"slices"
	"testing"
)

// Pipeline: A variable of Duq in the installer's environment reaches no program it starts.
func TestAVariableOfDuqInTheInstallersEnvironmentReachesNoProgramItStarts(t *testing.T) {
	t.Parallel()
	p := program{environ: []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock",
		"DUQ_HTTP_PORT=9999", "DUQ_TELEGRAM_BOT_TOKEN=secret", "COMPOSE_PROFILES=runtime"}}

	got := p.host("/opt/duq", nil).Environ

	if want := []string{"PATH=/usr/bin", "HOME=/root", "DOCKER_HOST=unix:///run/docker.sock"}; !slices.Equal(got, want) {
		t.Errorf("the environment of the installer's programs is %q; want %q", got, want)
	}
}
