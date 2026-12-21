package integration

import (
	"bufio"
	"context"
	"log/slog"
	"os/exec"
	"slices"
	"strconv"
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

// Pipeline: Stop returns though a child of the runtime holds its standard error, with every line the runtime wrote
// logged and nothing after it.
func TestStopReturnsThoughAChildHoldsStandardError(t *testing.T) {
	t.Parallel()
	lines := make(stderrLines, 4)
	p, err := process.Start(exec.CommandContext(t.Context(), "sh", "-c", `sleep 30 & echo $!; printf 'first\nlast words' >&2; exec cat`), slog.New(lines))
	if err != nil {
		t.Fatalf("process.Start = _, %v; want nil", err)
	}
	said, err := bufio.NewReader(p.Stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(said))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Kill(child, syscall.SIGKILL); err != nil {
			t.Error(err)
		}
	})
	if line := <-lines; line != "first" {
		t.Errorf("the first line process.Start logged = %q; want %q", line, "first")
	}

	if err := p.Stop(); err != nil {
		t.Fatalf("Stop() = %v; want nil", err)
	}

	if err := syscall.Kill(child, 0); err != nil {
		t.Errorf("kill(child, 0) after Stop = %v; want nil: the child holding standard error ended before Stop returned", err)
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
