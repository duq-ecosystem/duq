package e2e

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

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
	question := "Telegram bot token (create a bot with @BotFather): "
	var shown strings.Builder
	for !strings.HasSuffix(shown.String(), question) && p.out.Scan() {
		shown.WriteString(p.out.Text())
	}
	if !strings.HasSuffix(shown.String(), question) {
		t.Fatalf("the installer printed %q, without the question %q", shown.String(), question)
	}
	if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	_, code := p.exit()
	assertExit(t, code, p.stderr.String(), 130, "duq: interrupted")
}
