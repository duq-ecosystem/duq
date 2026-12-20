package main

import (
	"strings"
	"testing"
)

func TestPairingCodesAreRandomCharactersOfTheAlphabet(t *testing.T) {
	t.Parallel()
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	first, err := pairingCode()
	if err != nil {
		t.Fatal(err)
	}
	second, err := pairingCode()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{first, second} {
		if len(code) != 8 || strings.Trim(code, alphabet) != "" {
			t.Errorf("the code %q is not 8 characters of %s", code, alphabet)
		}
	}
	if first == second {
		t.Errorf("two codes are both %q", first)
	}
}
