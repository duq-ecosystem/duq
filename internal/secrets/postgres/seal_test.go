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

func TestASealedValueOpensWithItsKeyAndName(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	sealed, err := sealer.Seal("channel/example", "abc-secret")
	if err != nil {
		t.Fatalf("Seal() returned %v", err)
	}
	value, err := sealer.Open("channel/example", sealed)
	if err != nil {
		t.Fatalf("Open() returned %v", err)
	}
	if value != "abc-secret" {
		t.Errorf("the opened value is %q, want %q", value, "abc-secret")
	}
}

func TestASealedValueDoesNotOpenUnderAnotherName(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	sealed, err := sealer.Seal("channel/example", "abc-secret")
	if err != nil {
		t.Fatalf("Seal() returned %v", err)
	}
	if value, err := sealer.Open("engine/example", sealed); err == nil {
		t.Errorf("the value opened under another name to %q", value)
	}
}

func TestAnotherKeyDoesNotOpenAndTheErrorNamesTheStoreKey(t *testing.T) {
	t.Parallel()
	sealed, err := newSealer(t, testKey).Seal("channel/example", "abc-secret")
	if err != nil {
		t.Fatalf("Seal() returned %v", err)
	}
	value, err := newSealer(t, strings.Repeat("f", 64)).Open("channel/example", sealed)
	if err == nil {
		t.Fatalf("the value opened with another key to %q", value)
	}
	if !strings.Contains(err.Error(), "EXAMPLE_KEY") {
		t.Errorf("the error %q does not name EXAMPLE_KEY", err)
	}
}

func TestTwoSealingsOfOneValueDiffer(t *testing.T) {
	t.Parallel()
	sealer := newSealer(t, testKey)
	first, err := sealer.Seal("channel/example", "abc-secret")
	if err != nil {
		t.Fatalf("Seal() returned %v", err)
	}
	second, err := sealer.Seal("channel/example", "abc-secret")
	if err != nil {
		t.Fatalf("Seal() returned %v", err)
	}
	if bytes.Equal(first, second) {
		t.Error("two sealings of one value are equal")
	}
	for _, sealed := range [][]byte{first, second} {
		if value, err := sealer.Open("channel/example", sealed); err != nil || value != "abc-secret" {
			t.Errorf("a sealing opens to %q, %v; want %q", value, err, "abc-secret")
		}
	}
}

func TestAKeyThatIsNot64HexadecimalDigitsIsRefused(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "abc", testKey[:63], testKey + "00", strings.Repeat("g", 64), " " + testKey[1:]} {
		_, err := postgres.NewSealer("EXAMPLE_KEY", key)
		if err == nil {
			t.Errorf("the key %q is accepted", key)
			continue
		}
		if err.Error() != "EXAMPLE_KEY: the key is not 64 hexadecimal digits" {
			t.Errorf("the error of the key %q is %q, want the key's form", key, err)
		}
	}
}

func TestASealedValueShorterThanItsNonceDoesNotOpenAndTheErrorNamesTheStoreKey(t *testing.T) {
	t.Parallel()
	value, err := newSealer(t, testKey).Open("channel/example", []byte("short"))
	if err == nil {
		t.Fatalf("a value shorter than its nonce opened to %q", value)
	}
	if !strings.Contains(err.Error(), "EXAMPLE_KEY") {
		t.Errorf("the error %q does not name EXAMPLE_KEY", err)
	}
}
