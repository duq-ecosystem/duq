package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// nodeKey is a key of a node: 64 hexadecimal digits.
var nodeKey = strings.Repeat("0123456789abcdef", 4)

func TestTheCoreKeepsTheHashOfANodesKey(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), nodeKey+"\n", "rev", coreEnvironment(t), "node", "--name", "alpha")

	if r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("duq node exited with %d, stdout %q, stderr %q; want 0 and nothing printed", r.code, r.stdout, r.stderr)
	}
	sum := sha256.Sum256([]byte(nodeKey))
	if value, err := store.Get(t.Context(), secrets.Node("alpha")); err != nil || value != hex.EncodeToString(sum[:]) {
		t.Errorf("the store holds %q, %v under node/alpha; want the SHA-256 of the key", value, err)
	}
}

func TestANodeKeyOfAWrongFormIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), "abc", "rev", coreEnvironment(t), "node", "--name", "alpha")

	if want := (ran{code: 1, stderr: "duq: the node's key is not 64 hexadecimal digits\n"}); r != want {
		t.Errorf("duq node left %+v, want %+v", r, want)
	}
	if value, err := store.Get(t.Context(), secrets.Node("alpha")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("the store holds %q, %v under node/alpha; want ErrNotFound", value, err)
	}
}

func TestANodeNameOfAWrongFormIsRefused(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	r := runCoreOn(t, inMemory(identitytest.New(), store), nodeKey, "rev", coreEnvironment(t), "node", "--name", "Alpha.1")

	if want := (ran{code: 1, stderr: "duq: invalid node name\n"}); r != want {
		t.Errorf("duq node left %+v, want %+v", r, want)
	}
	if value, err := store.Get(t.Context(), secrets.Node("Alpha.1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("the store holds %q, %v under node/Alpha.1; want ErrNotFound", value, err)
	}
}
