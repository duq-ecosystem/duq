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
		t.Fatalf("NewSealer(%q, key) = %v; want nil", "EXAMPLE_KEY", err)
	}
	return sealer
}

// Pipeline: Two sealings of one value differ.
func TestTwoSealingsOfOneValueDifferAndOpenWithTheirKeyAndName(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	first, second := sealer.Seal("channel/example", "abc-secret"), sealer.Seal("channel/example", "abc-secret")
	if bytes.Equal(first, second) {
		t.Errorf("Seal(%q, %q) twice = %x and %x; want two different sealings", "channel/example", "abc-secret", first, second)
	}
	for _, sealed := range [][]byte{first, second} {
		if value, err := sealer.Open("channel/example", sealed); err != nil || value != "abc-secret" {
			t.Errorf("Open(%q, sealed) = %q, %v; want %q, nil", "channel/example", value, err, "abc-secret")
		}
	}
}

// Pipeline: A sealed value does not open under another name.
// Pipeline: Another key does not open the store.
// Pipeline: A sealed value shorter than its nonce does not open.
func TestASealedValueDoesNotOpenOtherwiseAndTheErrorNamesTheStoreKey(t *testing.T) {
	t.Parallel()
	sealed := newSealer(t, testKey).Seal("channel/example", "abc-secret")
	for name, c := range map[string]struct {
		key, name string
		sealed    []byte
	}{
		"another name":           {key: testKey, name: "engine/example", sealed: sealed},
		"another key":            {key: strings.Repeat("f", 64), name: "channel/example", sealed: sealed},
		"shorter than its nonce": {key: testKey, name: "channel/example", sealed: []byte("0123456789")},
	} {
		value, err := newSealer(t, c.key).Open(c.name, c.sealed)
		if err == nil || !strings.Contains(err.Error(), "EXAMPLE_KEY") || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s: Open(%q, sealed) = %q, %v; want an error that names %q and EXAMPLE_KEY", name, c.name, value, err, c.name)
		}
	}
}

func TestAKeyThatIsNot64HexadecimalDigitsIsRefused(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "abc", testKey[:63], testKey + "00", strings.Repeat("g", 64), " " + testKey[1:]} {
		if _, err := postgres.NewSealer("EXAMPLE_KEY", key); err == nil || err.Error() != "EXAMPLE_KEY: the key is not 64 hexadecimal digits" {
			t.Errorf("NewSealer(%q, %q) = %v; want the error %q", "EXAMPLE_KEY", key, err, "EXAMPLE_KEY: the key is not 64 hexadecimal digits")
		}
	}
}

func TestAValueSealedAgainOpensUnderItsNewNameAlone(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	sealed := sealer.Seal("connector/srv", "abc-secret")

	again, err := sealer.Reseal("connector/srv", "connector/other", sealed)

	if err != nil {
		t.Fatalf("Reseal(%q, %q) = _, %v; want nil", "connector/srv", "connector/other", err)
	}
	if value, err := sealer.Open("connector/other", again); err != nil || value != "abc-secret" {
		t.Errorf("Open(%q) of the value sealed again = %q, %v; want %q, nil", "connector/other", value, err, "abc-secret")
	}
	if value, err := sealer.Open("connector/srv", again); err == nil {
		t.Errorf("Open(%q) of the value sealed again = %q, nil; want an error", "connector/srv", value)
	}
	if again, err := sealer.Reseal("connector/another", "connector/other", sealed); err == nil {
		t.Errorf("Reseal(%q, %q) of a value sealed under %q = %x, nil; want an error", "connector/another", "connector/other", "connector/srv", again)
	}
}
