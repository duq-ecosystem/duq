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
		Token:          "1:" + strings.Repeat("a", 35), // the form of a bot token, of no bot
		APIURL:         "http://" + addr,
		PollTimeout:    50,
		ThinkingLength: 160,
		DraftLimits:    limits,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCoreStopsWhenTelegramCannotBeAskedAtStart(t *testing.T) {
	err := unreachable(t).Check(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "telegram getMe: ") {
		t.Fatalf("Check returned %v, want an error that starts with %q", err, "telegram getMe: ")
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
	err := unreachable(t).Check(context.Background())
	if err == nil {
		t.Fatal("Check returned no error")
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

// setVariables sets the adapter's variables to values of the form it accepts, and returns them.
func setVariables(t *testing.T) map[string]string {
	t.Helper()
	vars := map[string]string{
		"DUQ_TELEGRAM_BOT_TOKEN":            "1:" + strings.Repeat("a", 35),
		"DUQ_TELEGRAM_API_URL":              "http://127.0.0.1:1",
		"DUQ_TELEGRAM_POLL_TIMEOUT":         "50",
		"DUQ_TELEGRAM_THINKING_LENGTH":      "160",
		"DUQ_TELEGRAM_DRAFTS_SHORT":         "20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS": "5",
		"DUQ_TELEGRAM_DRAFTS_LONG":          "40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS":  "30",
	}
	for key, value := range vars {
		t.Setenv(key, value)
	}
	return vars
}

func TestTheAdapterBuildsTheChannelFromItsVariables(t *testing.T) {
	setVariables(t)
	ch, err := Adapter().New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ch.(channel.Pairing); !ok {
		t.Error("the channel cannot pair the owner")
	}
	if _, ok := ch.(channel.Drafts); !ok {
		t.Error("the channel cannot show drafts")
	}
}

func TestTheAdapterNamesAnEmptyVariable(t *testing.T) {
	for key := range setVariables(t) {
		t.Run(key, func(t *testing.T) {
			setVariables(t)
			t.Setenv(key, "")
			_, err := Adapter().New(slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("New returned %v, want an error that names %s", err, key)
			}
		})
	}
}

func TestTheAdapterNamesAMalformedVariable(t *testing.T) {
	for _, key := range []string{
		"DUQ_TELEGRAM_POLL_TIMEOUT", "DUQ_TELEGRAM_THINKING_LENGTH", "DUQ_TELEGRAM_DRAFTS_SHORT",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS", "DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
	} {
		t.Run(key, func(t *testing.T) {
			setVariables(t)
			t.Setenv(key, "soon")
			_, err := Adapter().New(slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err == nil || !strings.HasPrefix(err.Error(), key+": ") {
				t.Fatalf("New returned %v, want an error that starts with the variable", err)
			}
		})
	}
}

func TestTheAdapterRefusesADraftVariableNotAboveZero(t *testing.T) {
	for _, key := range []string{
		"DUQ_TELEGRAM_THINKING_LENGTH", "DUQ_TELEGRAM_DRAFTS_SHORT", "DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS",
		"DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
	} {
		t.Run(key, func(t *testing.T) {
			setVariables(t)
			t.Setenv(key, "0")
			_, err := Adapter().New(slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err == nil || err.Error() != key+": not above zero: 0" {
				t.Fatalf("New returned %v, want the variable not above zero", err)
			}
		})
	}
}

func TestTheCredentialCheckOfAnUnreachableTelegramIsAnError(t *testing.T) {
	credential := Adapter().Pairing.Credential
	value := func(_ context.Context, key string) (string, error) {
		if key != "DUQ_TELEGRAM_API_URL" {
			t.Errorf("the check asked for %s", key)
		}
		return "http://127.0.0.1:1", nil
	}
	problem, err := credential.Check(context.Background(), "1:"+strings.Repeat("a", 35), value)
	if err == nil || problem != "" {
		t.Fatalf("Check returned %q and %v, want no line and an error", problem, err)
	}
}
