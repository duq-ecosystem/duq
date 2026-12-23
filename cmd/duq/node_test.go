package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

// nodeKey is a key of a node: 64 hexadecimal digits.
var nodeKey = strings.Repeat("0123456789abcdef", 4)

// Pipeline: The core keeps the hash of a node's key.
func TestTheCoreKeepsTheHashOfANodesKey(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), nodeKey+"\n", "rev", coreEnvironment(t), "node", "--name", "alpha")

	if r != (ran{}) {
		t.Errorf("duq node --name alpha left %+v; want 0 and nothing printed", r)
	}
	sum := sha256.Sum256([]byte(nodeKey))
	if value, err := store.Get(t.Context(), secrets.Node("alpha")); err != nil || value != hex.EncodeToString(sum[:]) {
		t.Errorf("Get(node/alpha) after duq node = %q, %v; want the SHA-256 of the key, nil", value, err)
	}
}

// Pipeline: A key of a wrong form is refused.
func TestANodeKeyOfAWrongFormIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), "abc", "rev", coreEnvironment(t), "node", "--name", "alpha")

	if want := (ran{code: 1, stderr: "duq: the node's key is not 64 hexadecimal digits\n"}); r != want {
		t.Errorf("duq node --name alpha with the key abc left %+v; want %+v", r, want)
	}
	if value, err := store.Get(t.Context(), secrets.Node("alpha")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(node/alpha) after duq node = %q, %v; want %v", value, err, secrets.ErrNotFound)
	}
}

// Pipeline: A node name of a wrong form is refused.
func TestANodeNameOfAWrongFormIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), nodeKey, "rev", coreEnvironment(t), "node", "--name", "Alpha.1")

	if want := (ran{code: 1, stderr: "duq: invalid node name\n"}); r != want {
		t.Errorf("duq node --name Alpha.1 left %+v; want %+v", r, want)
	}
	if value, err := store.Get(t.Context(), secrets.Node("Alpha.1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(node/Alpha.1) after duq node = %q, %v; want %v", value, err, secrets.ErrNotFound)
	}
}

func TestTheCorePrintsTLSPinWhenRequested(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), nodeKey+"\n", "rev", coreEnvironment(t), "node", "--name", "alpha", "--tls-pin")

	if r.code != 0 || r.stderr != "" {
		t.Fatalf("duq node --tls-pin left %+v; want code 0 and empty stderr", r)
	}
	pin := strings.TrimSpace(r.stdout)
	if len(pin) != 44 {
		t.Fatalf("duq node --tls-pin stdout = %q (len %d); want 44-char base64 SPKI pin", pin, len(pin))
	}
	if _, err := tunneltls.ClientCredentials(pin); err != nil {
		t.Fatalf("ClientCredentials(%q) error = %v", pin, err)
	}
}

func TestEnsureVoiceChannelPairsOwnerAndAddsChannel(t *testing.T) {
	t.Parallel()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "1", Address: "1"}); err != nil {
		t.Fatal(err)
	}
	channels, err := ensureVoiceChannel(t.Context(), ":9093", id, []channel.Channel{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("ensureVoiceChannel() error = %v", err)
	}
	if len(channels) != 1 || channels[0].Name() != "voice" {
		t.Fatalf("channels = %v, want single voice channel", channels)
	}
	_, accounts, ok, err := id.Owner(t.Context())
	if err != nil || !ok || len(accounts) != 2 {
		t.Fatalf("Owner() = (%+v, %v, %v), want 2 accounts", accounts, ok, err)
	}
	// Empty acpAddr leaves channels unchanged; calling again does not duplicate voice channel.
	unchanged, err := ensureVoiceChannel(t.Context(), "", id, channels, slog.New(slog.DiscardHandler))
	if err != nil || len(unchanged) != 1 {
		t.Fatalf("ensureVoiceChannel(\"\") = (%d, %v), want (1, nil)", len(unchanged), err)
	}
	dedup, err := ensureVoiceChannel(t.Context(), ":9093", id, channels, slog.New(slog.DiscardHandler))
	if err != nil || len(dedup) != 1 {
		t.Fatalf("ensureVoiceChannel(existing) = (%d, %v), want (1, nil)", len(dedup), err)
	}
	// Identity Owner error propagates.
	if _, err := ensureVoiceChannel(t.Context(), ":9093", failingIdentity{ownerErr: errors.New("db down")}, nil, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("ensureVoiceChannel(ownerErr) expected error")
	}
	// Identity PairOwner error propagates.
	if _, err := ensureVoiceChannel(t.Context(), ":9093", failingIdentity{pairErr: errors.New("pair fail")}, nil, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("ensureVoiceChannel(pairErr) expected error")
	}
}

type failingIdentity struct {
	ownerErr error
	pairErr  error
}

func (f failingIdentity) Resolve(context.Context, string, string) (identity.User, bool, error) {
	return identity.User{}, false, nil
}
func (f failingIdentity) Owner(context.Context) (identity.User, []identity.Account, bool, error) {
	return identity.User{ID: "1", Owner: true}, nil, true, f.ownerErr
}
func (f failingIdentity) PairOwner(context.Context, identity.Account) error { return f.pairErr }
