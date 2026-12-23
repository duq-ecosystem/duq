package integration

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// stderrLines is a log handler that sends every line of standard error a process logs to its channel.
type stderrLines chan string

func (stderrLines) Enabled(context.Context, slog.Level) bool { return true }

func (h stderrLines) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "line" {
			h <- a.Value.String()
		}
		return true
	})
	return nil
}

func (h stderrLines) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h stderrLines) WithGroup(string) slog.Handler { return h }

// started starts the runtime cmd, which writes a line to its standard output once it has started a child that never
// exits by itself and holds the runtime's standard streams, and returns its process with its standard output past the
// line.
func started(t *testing.T, cmd *exec.Cmd, log *slog.Logger) (*process.Process, *bufio.Reader) {
	t.Helper()
	p, err := process.Start(cmd, log)
	if err != nil {
		t.Fatalf("process.Start = _, %v; want nil", err)
	}
	out := bufio.NewReader(p.Stdout)
	if _, err := out.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return p, out
}

// Pipeline: Killing a runtime ends its output though a child held it.
func TestKillingARuntimeEndsItsOutputThoughAChildHeldIt(t *testing.T) {
	t.Parallel()
	p, out := started(t, exec.CommandContext(t.Context(), "sh", "-c", "sleep 1001 & echo started; exec cat"), slog.New(slog.DiscardHandler))
	if err := p.Kill(); err != nil {
		t.Fatalf("Kill() = %v; want nil", err)
	}
	if _, err := io.ReadAll(out); err != nil {
		t.Errorf("reading the standard output of the killed runtime to its end = %v; want nil", err)
	}
	if err := p.Stop(); err != nil {
		t.Errorf("Stop() = %v; want nil", err)
	}
}

// Pipeline: A runtime that exits by itself leaves no child.
func TestARuntimeThatExitsByItselfLeavesNoChild(t *testing.T) {
	t.Parallel()
	p, out := started(t, exec.CommandContext(t.Context(), "sh", "-c", "sleep 1001 & echo started"), slog.New(slog.DiscardHandler))
	if err := p.Err(); err != nil || p.Running() {
		t.Fatalf("Err() = %v and Running() = %v; want nil and false", err, p.Running())
	}
	if _, err := io.ReadAll(out); err != nil {
		t.Errorf("reading the standard output of the exited runtime to its end = %v; want nil", err)
	}
	if err := p.Stop(); err != nil {
		t.Errorf("Stop() = %v; want nil", err)
	}
}

// A kill at the runtime's exit finds the runtime or nothing: no signal goes to a process that is gone.
func TestAKillAtTheRuntimesExitFindsTheRuntimeOrNothing(t *testing.T) {
	t.Parallel()
	for i := range 500 {
		p, err := process.Start(exec.CommandContext(t.Context(), "true"), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("run %d: process.Start = _, %v; want nil", i, err)
		}
		if err := p.Kill(); err != nil {
			t.Fatalf("run %d: Kill() of a runtime that exits = %v; want nil", i, err)
		}
		if err := p.Stop(); err != nil {
			t.Fatalf("run %d: Stop() = %v; want nil", i, err)
		}
		if err := p.Err(); errors.Is(err, syscall.ESRCH) {
			t.Fatalf("run %d: Err() = %v; want no signal sent to a process that is gone", i, err)
		}
	}
}

// Pipeline: A closed process logs nothing later.
// Pipeline: Stop returns though a child holds standard error: the child is gone, and every line the runtime wrote is
// logged and nothing after it.
// Pipeline: Stop returns though a child holds standard error.
func TestStopReturnsThoughAChildHoldsStandardError(t *testing.T) {
	t.Parallel()
	held, holder, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `sleep 1001 & echo started; printf 'first\nlast words' >&2; exec cat`)
	// The child holds the write end of a pipe of the test, which reads to its end once every holder is dead.
	cmd.ExtraFiles = []*os.File{holder}
	lines := make(stderrLines, 4)
	p, _ := started(t, cmd, slog.New(lines))
	if err := holder.Close(); err != nil {
		t.Fatal(err)
	}
	if line := <-lines; line != "first" {
		t.Errorf("the first line process.Start logged = %q; want %q", line, "first")
	}

	if err := p.Stop(); err != nil {
		t.Fatalf("Stop() = %v; want nil", err)
	}

	if _, err := io.ReadAll(held); err != nil {
		t.Errorf("reading the pipe the child held to its end = %v; want nil", err)
	}
	if err := held.Close(); err != nil {
		t.Error(err)
	}
	close(lines)
	var later []string
	for line := range lines {
		later = append(later, line)
	}
	if want := []string{"last words"}; !slices.Equal(later, want) {
		t.Errorf("the lines logged after the first and Stop = %q; want %q", later, want)
	}
}

// Pipeline: A runtime's last line of standard error is logged though it exited before Stop.
func TestTheLastLineOfARuntimeThatExitedIsLogged(t *testing.T) {
	t.Parallel()
	for i := range 500 {
		lines := make(stderrLines, 1)
		p, err := process.Start(exec.CommandContext(t.Context(), "sh", "-c", `printf 'last words' >&2`), slog.New(lines))
		if err != nil {
			t.Fatalf("run %d: process.Start = _, %v; want nil", i, err)
		}
		if err := p.Err(); err != nil {
			t.Fatalf("run %d: Err() = %v; want nil", i, err)
		}
		if err := p.Stop(); err != nil {
			t.Fatalf("run %d: Stop() = %v; want nil", i, err)
		}
		close(lines)
		if line := <-lines; line != "last words" {
			t.Fatalf("run %d: the line logged by Stop = %q; want %q", i, line, "last words")
		}
	}
}

// Pipeline: A runtime's standard error is logged by lines as before.
// Pipeline: A long line of standard error is read whole.
func TestALongLineOfStandardErrorIsReadWhole(t *testing.T) {
	t.Parallel()
	lines := make(stderrLines, 2)
	long := strings.Repeat("x", 70000)
	p, err := process.Start(exec.CommandContext(t.Context(), "sh", "-c", `{ head -c 70000 /dev/zero | tr '\0' x; printf '\nnext\n'; } >&2`), slog.New(lines))
	if err != nil {
		t.Fatalf("process.Start = _, %v; want nil", err)
	}
	if err := p.Err(); err != nil {
		t.Fatalf("Err() = %v; want nil", err)
	}
	if err := p.Stop(); err != nil {
		t.Fatalf("Stop() = %v; want nil", err)
	}
	close(lines)
	if first, second := <-lines, <-lines; first != long || second != "next" {
		t.Errorf("the lines logged by Stop = %d bytes and %q; want %d bytes of x and %q", len(first), second, len(long), "next")
	}
}
