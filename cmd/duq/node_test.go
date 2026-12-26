package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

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

func TestTheCoreStoresNodeUserTitleWhenGiven(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	titles := make(map[string]string)
	out := inMemory(identitytest.New(), store)
	origDB := out.database
	out.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := origDB(ctx, dsn, key)
		if err != nil {
			return db, err
		}
		db.nodes = stubNodesStore{titles: titles}
		return db, nil
	}

	r := runCoreOn(t, out, nodeKey+"\n", "rev", coreEnvironment(t), "node", "--name", "living-pc", "--title", "  ПК в гостиной  ")
	if r != (ran{}) {
		t.Fatalf("duq node --title left %+v; want code 0 and empty output", r)
	}
	if titles["living-pc"] != "ПК в гостиной" {
		t.Fatalf("stored title = %q, want %q", titles["living-pc"], "ПК в гостиной")
	}
}

func TestTheCoreCreatesNodeInviteAndRemovesNode(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	dbNodes := newStubInstallNodes()
	out := inMemory(identitytest.New(), store)
	origDB := out.database
	out.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := origDB(ctx, dsn, key)
		if err != nil {
			return db, err
		}
		db.nodes = dbNodes
		db.invites = dbNodes
		return db, nil
	}
	env := coreEnvironment(t)
	env["DUQ_CLIENT_ORIGIN"] = "https://duq.example"

	r := runCoreOn(t, out, "", "rev", env, "node", "--invite", "--title", "Кухня")
	if r.code != 0 || !strings.Contains(r.stdout, "https://duq.example/node-install/") {
		t.Fatalf("duq node --invite = %+v", r)
	}

	r = runCoreOn(t, out, "", "rev", env, "node", "--invite", "--android", "--title", "Телефон")
	if r.code != 0 || !strings.Contains(r.stdout, "/android") {
		t.Fatalf("duq node --invite --android = %+v", r)
	}

	r = runCoreOn(t, out, "", "rev", env, "node", "--remove", "--name", "kukhnya")
	if r.code != 0 {
		t.Fatalf("duq node --remove = %+v", r)
	}
}
