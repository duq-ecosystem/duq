package telegram

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// sender is a Telegram user who writes to the bot in these tests.
const sender = 4242

// unreachable returns a channel whose Bot API address is a port nothing listens on, so that every call fails.
func unreachable(t *testing.T) *Channel {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{
		Token:       "1:" + strings.Repeat("a", 35), // the form of a bot token, of no bot
		APIURL:      "http://" + addr,
		PollTimeout: 50,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCoreStopsWhenTelegramCannotBeAskedAtStart(t *testing.T) {
	err := unreachable(t).CheckToken(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "telegram getMe: ") {
		t.Fatalf("CheckToken returned %v, want an error that starts with %q", err, "telegram getMe: ")
	}
}

func TestUnsentFixedReplyLeavesTheUpdateUnconfirmed(t *testing.T) {
	update := telego.Update{UpdateID: 7, Message: &telego.Message{
		From: &telego.User{ID: sender},
		Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
	}}
	accept := func(context.Context, channel.Inbound) error {
		t.Error("a message without text reached accept")
		return nil
	}
	if err := unreachable(t).take(context.Background(), update, accept); err == nil {
		t.Fatal("take returned nil after the fixed reply could not be sent")
	}
}

func TestErrorOfACallDoesNotHoldTheToken(t *testing.T) {
	err := unreachable(t).CheckToken(context.Background())
	if err == nil {
		t.Fatal("CheckToken returned no error")
	}
	if strings.Contains(err.Error(), strings.Repeat("a", 35)) {
		t.Fatalf("the error holds the token: %v", err)
	}
}

func TestATelegramMessageCarriesTheCodeAsAStartCommandOrAsItself(t *testing.T) {
	const code = "K7PQ2MXA"
	for text, want := range map[string]bool{
		"/start K7PQ2MXA": true,
		"K7PQ2MXA":        true,
		"/start":          false,
		"k7pq2mxa":        false,
		"hello K7PQ2MXA":  false,
	} {
		if got := carries(text, code); got != want {
			t.Errorf("carries(%q, %q) = %v, want %v", text, code, got, want)
		}
	}
}

func TestTheTelegramLinkNamesTheBotAndTheCode(t *testing.T) {
	if got, want := startLink("duq_bot", "K7PQ2MXA"), "https://t.me/duq_bot?start=K7PQ2MXA"; got != want {
		t.Fatalf("startLink returned %q, want %q", got, want)
	}
}
