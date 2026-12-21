package postgres_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

var testKey = strings.Repeat("0123456789abcdef", 4)

func newSealer(t *testing.T, key string) *postgres.Sealer {
	t.Helper()
	sealer, err := postgres.NewSealer("EXAMPLE_KEY", key)
	if err != nil {
		t.Fatalf("NewSealer() returned %v", err)
	}
	return sealer
}

func TestTwoSealingsOfOneValueDifferAndOpenWithTheirKeyAndName(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	first, second := sealer.Seal("channel/example", "abc-secret"), sealer.Seal("channel/example", "abc-secret")
	if bytes.Equal(first, second) {
		t.Error("two sealings of one value are equal")
	}
	for _, sealed := range [][]byte{first, second} {
		if value, err := sealer.Open("channel/example", sealed); err != nil || value != "abc-secret" {
			t.Errorf("a sealing opens to %q, %v; want %q", value, err, "abc-secret")
		}
	}
}

func TestASealedValueDoesNotOpenOtherwiseAndTheErrorNamesTheStoreKey(t *testing.T) {
	t.Parallel()
	sealed := newSealer(t, testKey).Seal("channel/example", "abc-secret")
	for name, c := range map[string]struct {
		key, name string
		sealed    []byte
	}{
		"another name":           {key: testKey, name: "engine/example", sealed: sealed},
		"another key":            {key: strings.Repeat("f", 64), name: "channel/example", sealed: sealed},
		"shorter than its nonce": {key: testKey, name: "channel/example", sealed: []byte("short")},
	} {
		value, err := newSealer(t, c.key).Open(c.name, c.sealed)
		if err == nil || !strings.Contains(err.Error(), "EXAMPLE_KEY") {
			t.Errorf("%s: opened to %q, %v; want an error that names EXAMPLE_KEY", name, value, err)
		}
	}
}

func TestAKeyThatIsNot64HexadecimalDigitsIsRefused(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "abc", testKey[:63], testKey + "00", strings.Repeat("g", 64), " " + testKey[1:]} {
		if _, err := postgres.NewSealer("EXAMPLE_KEY", key); err == nil || err.Error() != "EXAMPLE_KEY: the key is not 64 hexadecimal digits" {
			t.Errorf("the key %q gives %v, want the error of the key's form", key, err)
		}
	}
}
