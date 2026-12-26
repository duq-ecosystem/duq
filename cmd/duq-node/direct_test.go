package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/node/host"
)

func TestMapHostDirectErr(t *testing.T) {
	t.Parallel()

	if !errors.Is(mapHostDirectErr(host.ErrDirectUnavailable), node.ErrDirectUnavailable) {
		t.Fatal("expected ErrDirectUnavailable mapping")
	}
	if !errors.Is(mapHostDirectErr(host.ErrDirectDigestMismatch), node.ErrDirectDigestMismatch) {
		t.Fatal("expected ErrDirectDigestMismatch mapping")
	}
	if !errors.Is(mapHostDirectErr(host.ErrDirectOutOfRange), node.ErrDirectOutOfRange) {
		t.Fatal("expected ErrDirectOutOfRange mapping")
	}
	plain := errors.New("plain")
	if !errors.Is(mapHostDirectErr(plain), plain) {
		t.Fatal("expected passthrough error")
	}
}

func TestHostDirectTransferValidation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := filepath.Join(dir, "f.bin")
	if err := os.WriteFile(src, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hostDirectTransfer{transport: host.DirectTransport{}}
	if _, err := h.OpenDirectRead(t.Context(), src, 10, strings.Repeat("a", 64), 5); !errors.Is(err, node.ErrDirectOutOfRange) {
		t.Fatalf("OpenDirectRead(OOR) = %v, want node.ErrDirectOutOfRange", err)
	}
	if _, err := h.OpenDirectRead(t.Context(), src, 0, "", 5); err == nil {
		t.Fatal("OpenDirectRead(empty token) expected error")
	}
	if _, err := h.PullDirect(t.Context(), []string{"127.0.0.1:1"}, "badpin", "tok", filepath.Join(dir, "o"), 0o600, true, 0, 100, func(node.DirectProgress) error { return nil }); !errors.Is(err, node.ErrDirectUnavailable) {
		t.Fatalf("PullDirect(bad pin) = %v, want node.ErrDirectUnavailable", err)
	}
}
