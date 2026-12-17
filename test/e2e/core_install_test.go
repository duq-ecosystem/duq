package e2e

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
)

// offeredChannels returns the registered channel adapters that implement the pairing, in the order of their names:
// the options of the installer's question Channel.
func offeredChannels(t *testing.T) ([]string, []*channel.Install) {
	t.Helper()
	var names []string
	var pairings []*channel.Install
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Pairing != nil {
			names = append(names, name)
			pairings = append(pairings, adapter.Pairing)
		}
	}
	if len(names) == 0 {
		t.Fatal("no channel adapter implements the pairing")
	}
	return names, pairings
}

// exampleLines returns the KEY=value lines of .env.example, in order.
func exampleLines() []string {
	var out []string
	for line := range strings.Lines(deploy.EnvExample) {
		if line = strings.TrimSuffix(line, "\n"); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func TestExtraArgumentAfterInstall(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), nil, "install", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}

func TestInterruptAtAQuestionEndsTheInstaller(t *testing.T) {
	// The answers come from a pipe that nobody writes to, so the installer waits at its first question.
	answers, unanswered, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(answers.Close(), unanswered.Close()); err != nil {
			t.Error(err)
		}
	})
	p := startWithInput(t, binary(t, "duq"), []string{"HOME=" + t.TempDir()}, answers, "install", "--dir", t.TempDir())
	// The question ends without a newline: the output is read rune by rune until it is printed.
	p.out.Split(bufio.ScanRunes)
	names, _ := offeredChannels(t)
	question := fmt.Sprintf("Channel [1-%d]: ", len(names))
	var shown strings.Builder
	for !strings.HasSuffix(shown.String(), question) && p.out.Scan() {
		shown.WriteString(p.out.Text())
	}
	if !strings.HasSuffix(shown.String(), question) {
		t.Fatalf("the installer printed %q, without the question %q", shown.String(), question)
	}
	var options strings.Builder
	for i, name := range names {
		fmt.Fprintf(&options, "%d) %s\n", i+1, name)
	}
	if shown.String() != options.String()+question {
		t.Errorf("the installer printed %q before its first question, want %q", shown.String(), options.String()+question)
	}
	if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	_, code := p.exit()
	assertExit(t, code, p.stderr.String(), 130, "duq: interrupted")
}
