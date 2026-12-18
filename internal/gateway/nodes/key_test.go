package nodes_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/gateway/nodes"
)

func TestKeepKeepsTheHashOfTheKey(t *testing.T) {
	t.Parallel()
	store := newMemoryStore()
	if err := nodes.Keep(t.Context(), store, "alpha", strings.NewReader(alphaKey+"\n")); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(alphaKey))
	want := map[string]string{"node/alpha": hex.EncodeToString(sum[:])}
	got := store.snapshot()
	if len(got) != 1 || got["node/alpha"] != want["node/alpha"] {
		t.Fatalf("store = %v, want %v", got, want)
	}
}

func TestKeepRefusesAKeyOfAWrongForm(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"abc", alphaKey + "\n\n", strings.Repeat("g", 64), alphaKey + "0"} {
		store := newMemoryStore()
		err := nodes.Keep(t.Context(), store, "alpha", strings.NewReader(key))
		if err == nil || err.Error() != "the node's key is not 64 hexadecimal digits" {
			t.Errorf("key %q: %v", key, err)
		}
		if len(store.snapshot()) != 0 {
			t.Errorf("key %q: the store was written", key)
		}
	}
}

func TestKeepRefusesAnInvalidName(t *testing.T) {
	t.Parallel()
	store := newMemoryStore()
	err := nodes.Keep(t.Context(), store, "Alpha.1", strings.NewReader(alphaKey))
	if err == nil || err.Error() != "invalid node name" {
		t.Fatalf("err = %v, want invalid node name", err)
	}
	if len(store.snapshot()) != 0 {
		t.Fatal("the store was written")
	}
}
