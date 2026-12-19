package main

import (
	"slices"
	"testing"
)

func TestSwitchIsGivenOnlyTheHomeDirectoryAndThePath(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		"HOME": "/home/owner", "PATH": "/usr/local/bin:/usr/bin", "DUQ_ENGINE": "claude", "DUQ_NODE_KEY": "key",
	}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	got := switchEnvironment(lookup)
	slices.Sort(got)
	want := []string{"HOME=/home/owner", "PATH=/usr/local/bin:/usr/bin"}
	if !slices.Equal(got, want) {
		t.Fatalf("environment of the switch = %q, want %q", got, want)
	}
}
