package nodes

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// Pipeline: The check takes a name of the pattern and refuses any other.
func TestTheCheckTakesANameOfThePatternAndRefusesAnyOther(t *testing.T) {
	t.Parallel()
	for text, valid := range map[string]bool{
		"server":      true,
		"my-laptop-2": true,
		"":            false,
		"Server":      false,
		"a--b":        false,
	} {
		name, err := ParseName(text)
		switch {
		case valid && (err != nil || name.String() != text):
			t.Errorf("ParseName(%q) = %q, %v; want %q, nil", text, name, err, text)
		case !valid && !errors.Is(err, ErrInvalidName):
			t.Errorf("ParseName(%q) = %q, %v; want %v", text, name, err, ErrInvalidName)
		}
	}
}

// Pipeline: A key of another form is no key.
func TestAKeyOfAnotherFormIsNoKey(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("0123456789abcdef", 4)
	key, err := ParseKey(text)
	sum := sha256.Sum256([]byte(text))
	if err != nil || key.Text() != text || key.Hash() != hex.EncodeToString(sum[:]) {
		t.Errorf("ParseKey(%q) = a key of the text %q and the hash %q, %v; want the text, its SHA-256 and nil",
			text, key.Text(), key.Hash(), err)
	}
	for _, other := range []string{"abc", strings.Repeat("g", KeyDigits), ""} {
		if _, err := ParseKey(other); !errors.Is(err, ErrInvalidKey) ||
			err.Error() != "the node's key is not 64 hexadecimal digits" {
			t.Errorf("ParseKey(%q) = %v; want %v", other, err, ErrInvalidKey)
		}
	}
}

func TestAKeyIsNeitherFormattedNorLogged(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("0123456789abcdef", 4)
	key, err := ParseKey(text)
	if err != nil {
		t.Fatal(err)
	}
	held := struct{ Key Key }{Key: key}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("key", "key", key, "held", held)
	slog.New(slog.NewTextHandler(&logged, nil)).Info("key", "key", key, "held", held)
	for _, out := range []string{
		fmt.Sprint(key), fmt.Sprintf("%v %+v %#v %s %q %x %X", key, key, key, key, key, key, key),
		fmt.Sprintf("%v %+v %#v", held, held, held), logged.String(),
	} {
		if strings.Contains(out, text) || strings.Contains(strings.ToLower(out), hex.EncodeToString([]byte(text))) {
			t.Errorf("the key's text is in %q", out)
		}
	}
}

func TestNodeIDGenerationAndValidation(t *testing.T) {
	t.Parallel()
	id, err := NewID()
	if err != nil {
		t.Fatalf("NewID() error = %v", err)
	}
	parsed, err := ParseID(id)
	if err != nil || parsed != id {
		t.Fatalf("ParseID(%q) = %q, %v; want %q, nil", id, parsed, err, id)
	}
	for _, bad := range []string{"", "laptop", "not-a-uuid", strings.ToUpper(id), id + "0"} {
		if _, err := ParseID(bad); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseID(%q) error = %v, want ErrInvalidID", bad, err)
		}
	}
}
