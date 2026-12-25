package release_test

import (
	"crypto/ed25519"
	"fmt"
	"testing"

	"github.com/duq-ecosystem/duq/internal/release"
)

// Pipeline: Only the program that was signed is taken
func TestOnlyTheProgramThatWasSignedIsTaken(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signature := ed25519.Sign(private, release.Statement("duq-node", "abc", []byte("ELF")))
	if err := release.Verify(public, "duq-node", "abc", []byte("ELF"), signature); err != nil {
		t.Errorf("Verify of the signed program = %v; want nil", err)
	}
	for name, c := range map[string]struct {
		key                     ed25519.PublicKey
		program, revision, data string
		signature               []byte
	}{
		"another_key":      {key: release.Key(), program: "duq-node", revision: "abc", data: "ELF", signature: signature},
		"another_program":  {key: public, program: "duq", revision: "abc", data: "ELF", signature: signature},
		"another_revision": {key: public, program: "duq-node", revision: "abd", data: "ELF", signature: signature},
		"other_content":    {key: public, program: "duq-node", revision: "abc", data: "ELF2", signature: signature},
		"no_signature":     {key: public, program: "duq-node", revision: "abc", data: "ELF"},
	} {
		want := fmt.Sprintf("%s of %q is not signed by the project's release key", c.program, c.revision)
		if err := release.Verify(c.key, c.program, c.revision, []byte(c.data), c.signature); err == nil || err.Error() != want {
			t.Errorf("%s: Verify = %v; want %q", name, err, want)
		}
	}
}
