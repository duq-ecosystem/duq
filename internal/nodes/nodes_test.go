package nodes_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

func TestTheCheckTakesANameOfThePatternAndRefusesAnyOther(t *testing.T) {
	t.Parallel()
	for text, valid := range map[string]bool{
		"server":      true,
		"my-laptop-2": true,
		"":            false,
		"Server":      false,
		"a--b":        false,
	} {
		name, err := nodes.ParseName(text)
		switch {
		case valid && (err != nil || name.String() != text):
			t.Errorf("ParseName(%q) = %q, %v; want %q, nil", text, name, err, text)
		case !valid && !errors.Is(err, nodes.ErrInvalidName):
			t.Errorf("ParseName(%q) = %q, %v; want %v", text, name, err, nodes.ErrInvalidName)
		}
	}
}

func TestAKeyOfAnotherFormIsNoKey(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("0123456789abcdef", 4)
	key, err := nodes.ParseKey(text)
	sum := sha256.Sum256([]byte(text))
	if err != nil || key.Text() != text || key.Hash() != hex.EncodeToString(sum[:]) {
		t.Errorf("ParseKey(%q) = a key of the text %q and the hash %q, %v; want the text, its SHA-256 and nil",
			text, key.Text(), key.Hash(), err)
	}
	for _, other := range []string{"abc", strings.Repeat("g", nodes.KeyDigits), ""} {
		if _, err := nodes.ParseKey(other); !errors.Is(err, nodes.ErrInvalidKey) ||
			err.Error() != "the node's key is not 64 hexadecimal digits" {
			t.Errorf("ParseKey(%q) = %v; want %v", other, err, nodes.ErrInvalidKey)
		}
	}
}
