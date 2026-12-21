package integration

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// TestTheSwitchIsGivenOnlyTheHomeDirectoryAndThePath runs the built node beside a program duq that writes its
// environment to standard error and fails, so the switch the core asks for answers with that environment.
func TestTheSwitchIsGivenOnlyTheHomeDirectoryAndThePath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	program := filepath.Join(dir, "duq-node")
	if err := os.Link(binary(t, "duq-node"), program); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "duq"), []byte("#!/bin/sh\nenv >&2\nexit 1\n"), 0o700); err != nil { //nolint:gosec // G306: a program the node runs.
		t.Fatal(err)
	}
	key := strings.Repeat("a1", nodes.KeyDigits/2)
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), nodes.KeyHash(key)); err != nil {
		t.Fatal(err)
	}
	l := link.New(store)
	server := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	server.RegisterService(l.Service())
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	home := t.TempDir()
	node := start(t, program, []string{"HOME=" + home, "PATH=/usr/bin:/bin", "DUQ_NODE_NAME=alpha", "DUQ_NODE_KEY=" + key,
		"DUQ_NODE_CORE_ADDR=" + listener.Addr().String()})
	for !strings.Contains(node.out.Text(), `"msg":"ready"`) {
		if !node.out.Scan() {
			t.Fatalf("the node ended before it was ready: %s", node.stderr)
		}
	}
	var remote *nodes.RemoteError
	if err := l.SwitchEngine(t.Context(), "alpha", "0123", "two"); !errors.As(err, &remote) {
		t.Fatalf("SwitchEngine(%q, %q, %q) = %v; want a *nodes.RemoteError of the program duq", "alpha", "0123", "two", err)
	}
	// The shell adds PWD of its own.
	given := slices.DeleteFunc(strings.Split(remote.Cause, "\n"), func(line string) bool {
		return strings.HasPrefix(line, "PWD=")
	})
	slices.Sort(given)
	if want := []string{"HOME=" + home, "PATH=/usr/bin:/bin"}; !slices.Equal(given, want) {
		t.Errorf("the environment SwitchEngine gives the program duq = %q; want %q", given, want)
	}
}
