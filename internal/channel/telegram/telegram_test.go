package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// sender is a Telegram user who writes to the bot in these tests.
const sender = 4242

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to the Bot API")
}

// unreachable returns a channel whose every call fails before it reaches Telegram.
func unreachable(t *testing.T) *Channel {
	t.Helper()
	return through(t, unreachableTransport{})
}

// through returns a channel whose calls go through transport.
func through(t *testing.T, transport http.RoundTripper) *Channel {
	t.Helper()
	c, err := New(Config{
		Token:       "1:" + strings.Repeat("a", 35), // the form of a bot token, of no bot
		APIURL:      "http://bot-api.invalid",
		PollTimeout: 50 * time.Second,
		PollGrace:   10 * time.Second,
		DraftLimits: limits,
		Transport:   transport,
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// call is one call of the Bot API that reached a recorder: its method and its body.
type call struct {
	method string
	body   map[string]any
}

// recorder is a transport that records every call and answers it with the status and the body answer returns for
// its method.
type recorder struct {
	answer func(method string) (status int, body string)
	mu     sync.Mutex
	calls  []call
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	c := call{method: path.Base(req.URL.Path)}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c.body); err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	r.calls = append(r.calls, c)
	r.mu.Unlock()
	status, body := r.answer(c.method)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// Calls returns the calls that reached r, in order.
func (r *recorder) Calls() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// recording returns a channel whose calls reach a recorder that answers them by answer, and the recorder.
func recording(t *testing.T, answer func(method string) (int, string)) (*Channel, *recorder) {
	t.Helper()
	r := &recorder{answer: answer}
	return through(t, r), r
}

// sentMessages answers every call as a sent message, numbered 101 onwards.
func sentMessages() func(string) (int, string) {
	var mu sync.Mutex
	next := 100
	return func(string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		next++
		return http.StatusOK, `{"ok":true,"result":{"message_id":` + strconv.Itoa(next) + `,"date":1,"chat":{"id":4242,"type":"private"}}}`
	}
}

// decoded returns the value of the JSON s.
func decoded(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPipelineATextIsSentAsItsMarkdown(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if err := c.Send(t.Context(), "4242", "Here is **bold** text"); err != nil {
		t.Fatal(err)
	}
	calls := r.Calls()
	if len(calls) != 1 || calls[0].method != "sendRichMessage" {
		t.Fatalf("the calls are %+v, want one sendRichMessage", calls)
	}
	if got, want := calls[0].body["rich_message"], decoded(t, `{"markdown":"Here is **bold** text"}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("the rich message is %v, want %v", got, want)
	}
}

func TestCoreStopsWhenTelegramCannotBeAskedAtStart(t *testing.T) {
	t.Parallel()
	err := unreachable(t).Check(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "telegram getMe: ") {
		t.Fatalf("Check returned %v, want an error that starts with %q", err, "telegram getMe: ")
	}
}

func TestATextlessPrivateMessageIsHandedOverWithAnEmptyText(t *testing.T) {
	t.Parallel()
	update := telego.Update{UpdateID: 7, Message: &telego.Message{
		From: &telego.User{ID: sender},
		Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
	}}
	var got []channel.Inbound
	accept := func(_ context.Context, m channel.Inbound) error {
		got = append(got, m)
		return nil
	}
	if err := unreachable(t).take(context.Background(), update, accept); err != nil {
		t.Fatal(err)
	}
	want := []channel.Inbound{{ID: "7", Sender: "4242", Address: "4242"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("accept got %+v, want %+v", got, want)
	}
}

// commandEntity is the entity Telegram marks a command with, at offset and of length in UTF-16 code units.
func commandEntity(offset, length int) []telego.MessageEntity {
	return []telego.MessageEntity{{Type: telego.EntityTypeBotCommand, Offset: offset, Length: length}}
}

func TestAMessageCarriesTheNameOfItsCommand(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		text     string
		entities []telego.MessageEntity
		want     string
	}{
		{"bare start", "/start", commandEntity(0, 6), "start"},
		{"start with the bot's username", "/start@duq_bot", commandEntity(0, 14), "start"},
		{"start with the bot's username and text", "/start@duq_bot hello", commandEntity(0, 14), "start"},
		{"start with text", "/start hello", commandEntity(0, 6), "start"},
		{"start with a deep link parameter", "/start K7PQ2MXA", commandEntity(0, 6), "start"},
		{"another command", "/help", commandEntity(0, 5), "help"},
		{"start without an entity", "/start", nil, ""},
		{"slash without an entity", "/notacommand", nil, ""},
		{"command not at offset 0", "hi /start", commandEntity(3, 6), ""},
		{"plain text", "hello", nil, ""},
		{"entity longer than the text", "/start", commandEntity(0, 9), ""},
		{"entity of no length", "/start", commandEntity(0, 0), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			update := telego.Update{UpdateID: 7, Message: &telego.Message{
				From:     &telego.User{ID: sender},
				Chat:     telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
				Text:     c.text,
				Entities: c.entities,
			}}
			var got channel.Inbound
			accept := func(_ context.Context, m channel.Inbound) error {
				got = m
				return nil
			}
			if err := unreachable(t).take(context.Background(), update, accept); err != nil {
				t.Fatal(err)
			}
			if got.Text != c.text || got.Command != c.want {
				t.Fatalf("accept got the text %q with the command %q, want %q with %q", got.Text, got.Command, c.text, c.want)
			}
		})
	}
}

func TestErrorOfACallDoesNotHoldTheToken(t *testing.T) {
	t.Parallel()
	err := unreachable(t).Check(context.Background())
	if err == nil {
		t.Fatal("Check returned no error")
	}
	if strings.Contains(err.Error(), strings.Repeat("a", 35)) {
		t.Fatalf("the error holds the token: %v", err)
	}
}

func TestATelegramMessageCarriesTheCodeAsAStartCommandOrAsItself(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	if got, want := startLink("duq_bot", "K7PQ2MXA"), "https://t.me/duq_bot?start=K7PQ2MXA"; got != want {
		t.Fatalf("startLink returned %q, want %q", got, want)
	}
}

// validVariables returns the adapter's variables with values of the form it accepts.
func validVariables() map[string]string {
	return map[string]string{
		"DUQ_TELEGRAM_API_URL":              "http://bot-api.invalid",
		"DUQ_TELEGRAM_POLL_TIMEOUT":         "50",
		"DUQ_TELEGRAM_POLL_GRACE":           "10",
		"DUQ_TELEGRAM_DRAFTS_SHORT":         "20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS": "5",
		"DUQ_TELEGRAM_DRAFTS_LONG":          "40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS":  "30",
	}
}

// credential is the credential of the channels these tests build through the adapter: the form of a bot token, of
// no bot.
var credential = "2:" + strings.Repeat("b", 35)

// newFrom builds the channel through the adapter from the variables vars and the credential.
func newFrom(vars map[string]string) (channel.Channel, error) {
	return newThrough(vars, unreachableTransport{})
}

// newThrough builds the channel through the adapter from the variables vars and the credential, its calls going
// through transport.
func newThrough(vars map[string]string, transport http.RoundTripper) (channel.Channel, error) {
	lookup := func(key string) (string, bool) {
		value, ok := vars[key]
		return value, ok
	}
	return Adapter().New(lookup, credential, transport, slog.New(slog.DiscardHandler))
}

// recordingTransport records the path of every request and lets none reach a server.
type recordingTransport struct {
	paths chan string
}

func (r recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.paths <- req.URL.Path
	return nil, errors.New("no route to the Bot API")
}

func TestAChannelBuiltWithACredentialUsesIt(t *testing.T) {
	t.Parallel()
	transport := recordingTransport{paths: make(chan string, 1)}
	ch, err := newThrough(validVariables(), transport)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.Check(t.Context()); err == nil {
		t.Fatal("Check through a transport that reaches no server returned no error")
	}
	if path := <-transport.paths; !strings.Contains(path, "/bot"+credential+"/") {
		t.Errorf("the call went to %q, want the bot of the credential", path)
	}
}

func TestTheAdapterBuildsTheChannelFromItsVariables(t *testing.T) {
	t.Parallel()
	ch, err := newFrom(validVariables())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ch.(channel.Pairing); !ok {
		t.Error("the channel cannot pair the owner")
	}
	if _, ok := ch.(channel.Drafts); !ok {
		t.Error("the channel cannot show drafts")
	}
	if _, ok := ch.(channel.Approvals); !ok {
		t.Error("the channel cannot handle approvals")
	}
	if err := ch.Check(t.Context()); err == nil || !strings.Contains(err.Error(), "no route to the Bot API") {
		t.Errorf("Check returned %v, want the error of the transport the adapter was given", err)
	}
}

func TestTheAdapterNamesAnEmptyVariable(t *testing.T) {
	t.Parallel()
	for key := range validVariables() {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			vars[key] = ""
			_, err := newFrom(vars)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("New returned %v, want an error that names %s", err, key)
			}
		})
	}
}

func TestTheAdapterNamesAMalformedVariable(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"DUQ_TELEGRAM_POLL_TIMEOUT", "DUQ_TELEGRAM_POLL_GRACE", "DUQ_TELEGRAM_DRAFTS_SHORT",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS", "DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			vars[key] = "soon"
			_, err := newFrom(vars)
			if err == nil || !strings.HasPrefix(err.Error(), key+": ") {
				t.Fatalf("New returned %v, want an error that starts with the variable", err)
			}
		})
	}
}

func TestTheAdapterRefusesADraftVariableNotAboveZero(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"DUQ_TELEGRAM_POLL_GRACE", "DUQ_TELEGRAM_DRAFTS_SHORT", "DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS",
		"DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			vars[key] = "0"
			_, err := newFrom(vars)
			if err == nil || err.Error() != key+": not above zero: 0" {
				t.Fatalf("New returned %v, want the variable not above zero", err)
			}
		})
	}
}

func TestTheAdapterReadsItsVariablesIntoItsConfiguration(t *testing.T) {
	t.Parallel()
	got, err := readVariables(func(key string) (string, bool) {
		value, ok := validVariables()[key]
		return value, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		APIURL: "http://bot-api.invalid", PollTimeout: 50 * time.Second, PollGrace: 10 * time.Second,
		DraftLimits: []Limit{{Calls: 20, Within: 5 * time.Second}, {Calls: 40, Within: 30 * time.Second}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the configuration is %+v, want %+v", got, want)
	}
}

func TestACredentialNotOfATokensFormIsNamedAsTheChannelsCredential(t *testing.T) {
	t.Parallel()
	lookup := func(key string) (string, bool) {
		value, ok := validVariables()[key]
		return value, ok
	}
	_, err := Adapter().New(lookup, "abc", unreachableTransport{}, slog.New(slog.DiscardHandler))
	if err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
		t.Fatalf("New returned %v, want an error that names the credential of the channel telegram", err)
	}
}

// unauthorizedTransport answers every request as the Bot API answers the call of a bot whose token it rejects.
type unauthorizedTransport struct{}

func (unauthorizedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusUnauthorized,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"ok":false,"error_code":401,"description":"Unauthorized"}`)),
		Request:    req,
	}, nil
}

func TestACheckOfATokenTelegramRejectsNamesTheChannelsCredential(t *testing.T) {
	t.Parallel()
	ch, err := newThrough(validVariables(), unauthorizedTransport{})
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.Check(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
		t.Fatalf("Check returned %v, want an error that names the credential of the channel telegram", err)
	}
}

func TestTheInstallersCheckAsksTelegramThroughTheGivenTransport(t *testing.T) {
	t.Parallel()
	value := func(context.Context, string) (string, error) { return "https://api.telegram.invalid", nil }

	refusal, err := Adapter().Install.Credential.Check(t.Context(), "123456:"+strings.Repeat("a", 35), value, unauthorizedTransport{})

	if err != nil || refusal != tokenRefused {
		t.Errorf("Check = %q, %v; want %q, nil", refusal, err, tokenRefused)
	}
}

func TestTheCredentialCheckOfAnUnreachableTelegramIsAnError(t *testing.T) {
	t.Parallel()
	value := func(_ context.Context, key string) (string, error) {
		if key != "DUQ_TELEGRAM_API_URL" {
			t.Errorf("the check asked for %s", key)
		}
		return "https://api.telegram.invalid", nil
	}

	refusal, err := Adapter().Install.Credential.Check(t.Context(), "123456:"+strings.Repeat("a", 35), value, unreachableTransport{})

	if err == nil || refusal != "" {
		t.Fatalf("Check = %q, %v; want no line and an error", refusal, err)
	}
}
