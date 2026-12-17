package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDeploymentRefusesAnArgumentThatIsNotAHash(t *testing.T) {
	built, err := os.ReadFile(binary(t, "duq"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	program := filepath.Join(dir, "duq")
	if err := os.WriteFile(program, built, 0o700); err != nil { //nolint:gosec // G306: the copy is a program to run.
		t.Fatal(err)
	}
	hash := strings.Repeat("0123456789", 4)
	for name, args := range map[string][]string{
		"a command":      {"id; reboot"},
		"no argument":    nil,
		"two hashes":     {hash, hash},
		"39 characters":  {hash[:39]},
		"uppercase":      {strings.ToUpper(strings.Repeat("abcdef0123", 4))},
		"a flag of help": {"-h"},
	} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := run(t, program, coreEnv(t), append([]string{"deploy"}, args...)...)
			assertExit(t, code, stderr, 2, "duq: not a commit hash")
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if !slices.Equal(names, []string{"duq"}) {
				t.Errorf("the program's directory holds %v, want [duq]", names)
			}
			if after, err := os.ReadFile(program); err != nil || !bytes.Equal(after, built) {
				t.Errorf("the program changed (%v)", err)
			}
		})
	}
}
