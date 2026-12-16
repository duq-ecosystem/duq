package install

import (
	"bufio"
	"context"
	"errors"
	"io"
	"testing"
)

func TestInterruptEndsAQuestionNobodyAnswers(t *testing.T) {
	answers, unanswered := io.Pipe()
	t.Cleanup(func() {
		if err := unanswered.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, interrupt := context.WithCancel(t.Context())
	interrupt()
	c := &config{o: Options{Out: io.Discard}, answers: bufio.NewReader(answers)}
	if _, err := c.ask(ctx, "Telegram bot token (create a bot with @BotFather): "); !errors.Is(err, context.Canceled) {
		t.Fatalf("ask returned %v, want %v", err, context.Canceled)
	}
}
