package integration

import (
	"bufio"
	"io"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/packages"
)

// Pipeline: The end of a session kills what the package started.
// The program has the environment of its command and no other,
// and the child it leaves holds its output, which ends once the child is killed with it.
func TestThePackagesProgramIsKilledWithWhatItStarted(t *testing.T) {
	t.Parallel()
	p, err := packages.Spawn(packages.Command{
		Args: []string{"/bin/sh", "-c", `/bin/sleep 1001 & echo "$NOTES_KEY ${HOME-none}"; exec /bin/cat`},
		Env:  []string{"NOTES_KEY=k"}, Dir: t.TempDir(),
	}, func(line string) { t.Errorf("the program wrote the error %q; want none", line) })
	if err != nil {
		t.Fatalf("Spawn() = _, %v; want nil", err)
	}
	out := bufio.NewReader(p.Stdout)
	if got, err := out.ReadString('\n'); err != nil || got != "k none\n" {
		t.Errorf("the program wrote %q, %v; want its variable and no home", got, err)
	}

	if err := p.Kill(); err != nil {
		t.Fatalf("Kill() = %v; want nil", err)
	}

	if rest, err := io.ReadAll(out); err != nil || len(rest) != 0 {
		t.Errorf("the output after the kill = %q, %v; want its end", rest, err)
	}
	if err := p.Stop(); err != nil {
		t.Errorf("Stop() = %v; want nil", err)
	}
}
