package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/adapter"
)

// sender is a Telegram user who writes to the bot in these tests.
const sender = 4242

// bot is Telegram's answer to getMe of the bot of these tests.
const bot = `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"Duq","username":"duq_bot"}}`

// acknowledged is Telegram's answer to an answerCallbackQuery it accepts.
const acknowledged = `{"ok":true,"result":true}`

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

// through returns the channel the adapter builds from validVariables and the credential, its calls going through
// transport.
func through(t *testing.T, transport http.RoundTripper) *Channel {
	t.Helper()
	c, err := newThrough(validVariables(), transport)
	if err != nil {
		t.Fatalf("Adapter.New = %v; want nil", err)
	}
	ch, ok := c.(*Channel)
	if !ok {
		t.Fatalf("Adapter.New built %T; want *Channel", c)
	}
	return ch
}

// call is one call of the Bot API that reached a recorder: its path, its method and its body.
type call struct {
	path   string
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
	c := call{path: req.URL.Path, method: path.Base(req.URL.Path)}
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		mediaType, params, parseErr := mime.ParseMediaType(req.Header.Get("Content-Type"))
		if parseErr == nil && strings.HasPrefix(mediaType, "multipart/") {
			c.body = map[string]any{}
			mr := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
			for {
				part, err := mr.NextPart()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					return nil, err
				}
				val, err := io.ReadAll(part)
				if err != nil {
					return nil, err
				}
				if part.FileName() != "" {
					c.body[part.FormName()] = map[string]any{"filename": part.FileName(), "size": float64(len(val))}
				} else {
					c.body[part.FormName()] = string(val)
				}
			}
		} else if err := json.Unmarshal(raw, &c.body); err != nil {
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
		t.Fatalf("json.Unmarshal(%s) = %v; want nil", s, err)
	}
	return v
}

func TestPipelineATextIsSentAsItsMarkdown(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	if _, err := c.Send(t.Context(), "4242", "Here is **bold** text", 0); err != nil {
		t.Fatalf("Send(%q, %q) = %v; want nil", "4242", "Here is **bold** text", err)
	}
	calls := r.Calls()
	if len(calls) != 1 || calls[0].method != "sendRichMessage" {
		t.Fatalf("Send made the calls %+v; want one sendRichMessage", calls)
	}
	if got, want := calls[0].body["rich_message"], decoded(t, `{"markdown":"Here is **bold** text"}`); !reflect.DeepEqual(got, want) {
		t.Errorf("Send sent the rich message %v; want %v", got, want)
	}
}

// Pipeline: A call that cannot reach Telegram is told without the token.
func TestACheckThatCannotReachTelegramNamesTheCallWithoutTheToken(t *testing.T) {
	t.Parallel()
	err := unreachable(t).Check(t.Context())
	if err == nil || !strings.HasPrefix(err.Error(), "telegram getMe: ") || strings.Contains(err.Error(), credential) {
		t.Errorf("Check() = %v; want an error that starts with %q and holds no token", err, "telegram getMe: ")
	}
}

func TestATextlessPrivateMessageIsHandedOverWithAnEmptyText(t *testing.T) {
	t.Parallel()
	got := receive(t, nil, nil, privateMessage(7, sender, "", nil))
	if want := []channel.Inbound{{ID: "4242/1", Sender: "4242", SenderName: "Owner", Address: "4242", MessageID: "1", ChatKind: "private", Addressed: true}}; !errors.Is(got.err, context.Canceled) || !reflect.DeepEqual(got.accepted, want) {
		t.Errorf("Receive returned %v and accept got %+v; want the error of its context and %+v", got.err, got.accepted, want)
	}
	if last := got.calls[len(got.calls)-1]; last.method != "getUpdates" || last.body["offset"] != float64(8) {
		t.Errorf("Receive's last call is %s from %v; want getUpdates from %d", last.method, last.body["offset"], 8)
	}
}

// commandEntity is the entity Telegram marks a command with, at offset and of length in UTF-16 code units.
func commandEntity(offset, length int) []telego.MessageEntity {
	return []telego.MessageEntity{{Type: telego.EntityTypeBotCommand, Offset: offset, Length: length}}
}

func TestAMessageCarriesTheNameAndTheWordsOfItsCommand(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		text     string
		entities []telego.MessageEntity
		want     string
		words    []string
	}{
		{name: "bare_start", text: "/start", entities: commandEntity(0, 6), want: "start"},
		{name: "start_with_the_bots_username", text: "/start@duq_bot", entities: commandEntity(0, 14), want: "start"},
		{name: "start_with_the_bots_username_and_text", text: "/start@duq_bot hello", entities: commandEntity(0, 14), want: "start", words: []string{"hello"}},
		{name: "start_with_text", text: "/start hello", entities: commandEntity(0, 6), want: "start", words: []string{"hello"}},
		{name: "start_with_a_deep_link_parameter", text: "/start K7PQ2MXA", entities: commandEntity(0, 6), want: "start", words: []string{"K7PQ2MXA"}},
		{name: "another_command", text: "/help", entities: commandEntity(0, 5), want: "help"},
		// Pipeline: The adapter cuts a command's name and its words.
		{name: "engine_with_the_bots_username_and_a_word", text: "/engine@duq_bot native", entities: commandEntity(0, 15), want: "engine", words: []string{"native"}},
		{name: "start_without_an_entity", text: "/start"},
		{name: "slash_without_an_entity", text: "/notacommand"},
		{name: "command_not_at_offset_0", text: "hi /start", entities: commandEntity(3, 6)},
		{name: "plain_text", text: "hello"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := receive(t, nil, nil, privateMessage(7, sender, c.text, c.entities))
			if !errors.Is(r.err, context.Canceled) || len(r.accepted) != 1 {
				t.Fatalf("Receive returned %v and accept got %+v; want the error of its context and one message", r.err, r.accepted)
			}
			if got := r.accepted[0]; got.Text != c.text || got.Command != c.want || !slices.Equal(got.Words, c.words) {
				t.Errorf("Receive gave accept the text %q with the command %q and the words %q; want %q with %q and %q", got.Text, got.Command, got.Words, c.text, c.want, c.words)
			}
		})
	}
}

func TestPipelineAnEntityOutsideTheTextIsHandedOverAsPlainTextAndReceptionContinues(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		length int
	}{
		{name: "length_9_for_text_of_2", length: 9},
		{name: "length_0", length: 0},
		{name: "length_-1", length: -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			odd := privateMessage(7, sender, "/a", commandEntity(0, c.length))
			next := privateMessage(8, sender, "hello", nil)
			r := receive(t, nil, nil, odd, next)
			want := []channel.Inbound{
				{ID: "4242/1", Sender: "4242", SenderName: "Owner", Address: "4242", Text: "/a", MessageID: "1", ChatKind: "private", Addressed: true},
				{ID: "4242/1", Sender: "4242", SenderName: "Owner", Address: "4242", Text: "hello", MessageID: "1", ChatKind: "private", Addressed: true},
			}
			if !errors.Is(r.err, context.Canceled) || !reflect.DeepEqual(r.accepted, want) {
				t.Errorf("Receive returned %v and accept got %+v; want context.Canceled and %+v", r.err, r.accepted, want)
			}
			wantLog := `"level":"ERROR","msg":"telegram entity outside its text","chat":4242,"message":1`
			if !strings.Contains(r.logged, wantLog) {
				t.Errorf("Receive logged %s; want %s", r.logged, wantLog)
			}
			if last := r.calls[len(r.calls)-1]; last.method != "getUpdates" || last.body["offset"] != float64(9) {
				t.Errorf("last getUpdates = %v; want offset 9", last)
			}
		})
	}
}

func TestPipelineAnErrorOfAcceptStopsReceiveWithoutConfirmingTheUpdate(t *testing.T) {
	t.Parallel()
	acceptErr := errors.New("journal down")
	msg := privateMessage(7, sender, "hello", nil)
	r := receive(t, acceptErr, nil, msg)
	if !errors.Is(r.err, acceptErr) {
		t.Errorf("Receive returned %v; want %v", r.err, acceptErr)
	}
	if len(r.calls) != 1 {
		t.Errorf("Receive made %d calls; want 1 getUpdates without advancing offset", len(r.calls))
	}
}

// privateMessage is an update of a message of the user from in a private chat, as getUpdates returns it.
func privateMessage(updateID, from int, text string, entities []telego.MessageEntity) telego.Update {
	return telego.Update{UpdateID: updateID, Message: &telego.Message{
		MessageID: 1, Date: 1, Text: text, Entities: entities,
		From: &telego.User{ID: int64(from), FirstName: "Owner"},
		Chat: telego.Chat{ID: int64(from), Type: telego.ChatTypePrivate},
	}}
}

// updatesOf answers the first getUpdates with updates and every later call with none.
func updatesOf(t *testing.T, updates ...telego.Update) func(string) (int, string) {
	t.Helper()
	first, err := json.Marshal(updates)
	if err != nil {
		t.Fatalf("json.Marshal(%+v) = %v; want nil", updates, err)
	}
	var mu sync.Mutex
	asked := false
	return func(string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if asked {
			return http.StatusOK, `{"ok":true,"result":[]}`
		}
		asked = true
		return http.StatusOK, `{"ok":true,"result":` + string(first) + `}`
	}
}

// Pipeline: A Telegram message carries the code as a start command or as itself.
func TestAMessageCarriesTheCodeAsAStartCommandOrAsItself(t *testing.T) {
	t.Parallel()
	const code, other = "K7PQ2MXA", 7
	for _, c := range []struct {
		text     string
		entities []telego.MessageEntity
		carries  bool
	}{
		{text: "/start K7PQ2MXA", entities: commandEntity(0, 6), carries: true},
		{text: "/start@duq_bot K7PQ2MXA", entities: commandEntity(0, 14), carries: true},
		{text: "K7PQ2MXA", carries: true},
		{text: "/start", entities: commandEntity(0, 6)},
		{text: "/start K7PQ2MXA"},
		{text: "k7pq2mxa"},
		{text: "hello K7PQ2MXA"},
	} {
		ch, _ := recording(t, updatesOf(t, privateMessage(9, sender, c.text, c.entities), privateMessage(10, other, code, nil)))
		peer, err := ch.Paired(t.Context(), code)
		if err != nil {
			t.Fatalf("Paired(%q) after %q = %v; want nil", code, c.text, err)
		}
		if got := peer.ExternalID == strconv.Itoa(sender); got != c.carries {
			t.Errorf("Paired(%q) took the message %q with %v as carrying the code: %v; want %v", code, c.text, c.entities, got, c.carries)
		}
	}
}

func TestPipelineMessageWithoutTheCodeDoesNotPair(t *testing.T) {
	t.Parallel()
	const code, other = "K7PQ2MXA", 7
	c, r := recording(t, updatesOf(t, privateMessage(9, other, "hello", nil), privateMessage(10, sender, code, nil)))
	peer, err := c.Paired(t.Context(), code)
	if err != nil {
		t.Fatalf("Paired(%q) = %v; want nil", code, err)
	}
	if want := (channel.Peer{ExternalID: "4242", Address: "4242", Name: "Owner"}); peer != want {
		t.Errorf("Paired(%q) = %+v; want %+v, the sender of the code", code, peer, want)
	}
	if calls := r.Calls(); len(calls) != 2 || calls[1].body["offset"] != float64(11) {
		t.Errorf("Paired made the calls %+v; want a poll, then a getUpdates from 11 that confirms both messages", calls)
	}
}

// Pipeline: The Telegram link names the bot and the code.
func TestTheTelegramLinkNamesTheBotAndTheCode(t *testing.T) {
	t.Parallel()
	ch, _ := recording(t, func(string) (int, string) {
		return http.StatusOK, bot
	})
	link, err := ch.Link(t.Context(), "K7PQ2MXA")
	if err != nil || link != "https://t.me/duq_bot?start=K7PQ2MXA" {
		t.Errorf("Link(%q) = %q, %v; want %q, nil", "K7PQ2MXA", link, err, "https://t.me/duq_bot?start=K7PQ2MXA")
	}
}

// validVariables returns the adapter's variables with values of the form it accepts.
func validVariables() map[string]string {
	return map[string]string{
		"DUQ_TELEGRAM_API_URL":              "http://bot-api.invalid",
		"DUQ_TELEGRAM_POLL_TIMEOUT":         "50",
		"DUQ_TELEGRAM_POLL_GRACE":           "10",
		"DUQ_TELEGRAM_CALL_TIMEOUT":         "30",
		"DUQ_TELEGRAM_DRAFTS_SHORT":         "20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS": "5",
		"DUQ_TELEGRAM_DRAFTS_LONG":          "40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS":  "30",
	}
}

// credential is the credential of the channels these tests build through the adapter: the form of a bot token, of
// no bot.
var credential = "2:" + strings.Repeat("b", 35)

// newThrough builds the channel through the adapter from the variables vars and the credential, its calls going
// through transport.
func newThrough(vars map[string]string, transport http.RoundTripper) (adapter.Checked, error) {
	return Adapter(transport).New(lookupOf(vars), credential, slog.New(slog.DiscardHandler))
}

// lookupOf returns the lookup of the variables vars.
func lookupOf(vars map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := vars[key]
		return value, ok
	}
}

func TestAChannelBuiltWithACredentialUsesIt(t *testing.T) {
	t.Parallel()
	ch, r := recording(t, func(string) (int, string) { return http.StatusOK, bot })
	if err := ch.Check(t.Context()); err != nil {
		t.Fatalf("Check() = %v; want nil", err)
	}
	if calls := r.Calls(); len(calls) != 1 || calls[0].path != "/bot"+credential+"/getMe" {
		t.Errorf("Check made the calls %+v; want getMe of the bot of the credential through the transport the adapter was given", calls)
	}
}

func TestTheAdapterRefusesAChannelWithoutATransport(t *testing.T) {
	t.Parallel()
	if _, err := newThrough(validVariables(), nil); err == nil {
		t.Error("New of the adapter without a transport = nil error; want the refusal of a client without a transport")
	}
}

// integers are the variables of the adapter that hold an integer above zero.
var integers = []string{
	"DUQ_TELEGRAM_POLL_TIMEOUT", "DUQ_TELEGRAM_POLL_GRACE", "DUQ_TELEGRAM_CALL_TIMEOUT", "DUQ_TELEGRAM_DRAFTS_SHORT",
	"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS", "DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
}

// Pipeline: An adapter builds its channel without a call to the platform.
// Pipeline: A number of the Telegram adapter that is not above zero is refused by its name.
// Pipeline: A draft limit of zero stops the core.
func TestTheAdapterBuildsItsChannelWithoutACallOrNamesWhatItRefuses(t *testing.T) {
	t.Parallel()
	type row struct {
		name       string
		key, value string
		credential string
		// refused is what the error holds; empty for a channel built.
		refused string
	}
	rows := append(make([]row, 0, 3+len(validVariables())+2*len(integers)),
		row{name: "valid", credential: credential},
		row{name: "a_url_that_does_not_parse", key: "DUQ_TELEGRAM_API_URL", value: "://", credential: credential, refused: "DUQ_TELEGRAM_API_URL: "},
		row{name: "a_credential_not_of_a_tokens_form", credential: "abc", refused: "the credential of the channel telegram: "},
	)
	for key := range validVariables() {
		rows = append(rows, row{name: key + "_empty", key: key, credential: credential, refused: `"` + key + `"`})
	}
	for _, key := range integers {
		rows = append(rows,
			row{name: key + "_malformed", key: key, value: "soon", credential: credential, refused: key + ": "},
			row{name: key + "_zero", key: key, value: "0", credential: credential, refused: key + ": "})
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			if c.key != "" {
				vars[c.key] = c.value
			}
			r := &recorder{answer: sentMessages()}
			ch, err := Adapter(r).New(lookupOf(vars), c.credential, slog.New(slog.DiscardHandler))
			if c.refused == "" && (err != nil || ch == nil) {
				t.Errorf("Adapter.New = %v, %v; want a channel and nil", ch, err)
			}
			if c.refused != "" && (ch != nil || err == nil || !strings.Contains(err.Error(), c.refused) || errors.Is(err, errRefused)) {
				t.Errorf("Adapter.New with %s=%q and the credential %q = %v, %v; want no channel and an error that holds %q and is not %v",
					c.key, c.value, c.credential, ch, err, c.refused, errRefused)
			}
			if calls := r.Calls(); len(calls) != 0 {
				t.Errorf("Adapter.New made the calls %+v; want none", calls)
			}
		})
	}
}

// rejected answers every call as the Bot API answers the call of a bot whose token it rejects with status.
func rejected(status int) func(string) (int, string) {
	return func(string) (int, string) {
		return status, `{"ok":false,"error_code":` + strconv.Itoa(status) + `,"description":"Unauthorized"}`
	}
}

func TestACheckOfATokenTelegramRejectsNamesTheChannelsCredential(t *testing.T) {
	t.Parallel()
	ch, err := newThrough(validVariables(), &recorder{answer: rejected(http.StatusUnauthorized)})
	if err != nil {
		t.Fatalf("Adapter.New = %v; want nil", err)
	}
	if err := ch.Check(t.Context()); !errors.Is(err, errRefused) || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
		t.Errorf("Check() = %v; want %v with the text starting %q", err, errRefused, "the credential of the channel telegram: ")
	}
}

func TestPipelineARefusedCredentialIsToldApartFromAnAcceptedOne(t *testing.T) {
	t.Parallel()
	value := lookupOf(map[string]string{"DUQ_TELEGRAM_API_URL": "https://api.telegram.invalid", "DUQ_TELEGRAM_CALL_TIMEOUT": "30"})
	known := &recorder{answer: func(string) (int, string) { return http.StatusOK, bot }}
	token := "123456:" + strings.Repeat("a", 35)

	reason, err := Adapter(&recorder{answer: rejected(http.StatusUnauthorized)}).Install.Credential.Check(t.Context(), token, value)
	accepted, acceptedErr := Adapter(known).Install.Credential.Check(t.Context(), token, value)

	if err != nil || reason != tokenRefused {
		t.Errorf("Install.Credential.Check of a token Telegram rejects = %q, %v; want %q, nil", reason, err, tokenRefused)
	}
	if acceptedErr != nil || accepted != "" {
		t.Errorf("Install.Credential.Check of a token Telegram knows = %q, %v; want \"\", nil", accepted, acceptedErr)
	}
}

// Pipeline: The check of a credential the platform cannot be asked about is an error.
func TestTheCredentialCheckOfAnUnreachableTelegramIsAnError(t *testing.T) {
	t.Parallel()
	value := lookupOf(map[string]string{"DUQ_TELEGRAM_API_URL": "https://api.telegram.invalid", "DUQ_TELEGRAM_CALL_TIMEOUT": "30"})

	reason, err := Adapter(unreachableTransport{}).Install.Credential.Check(t.Context(), "123456:"+strings.Repeat("a", 35), value)

	if err == nil || reason != "" {
		t.Errorf("Install.Credential.Check with Telegram unreachable = %q, %v; want \"\" and an error", reason, err)
	}
}

// Pipeline: The check names an absent variable once.
func TestTheCredentialCheckNamesAnAbsentAddressOnce(t *testing.T) {
	t.Parallel()
	reason, err := Adapter(unreachableTransport{}).Install.Credential.Check(t.Context(), credential, lookupOf(nil))
	if err == nil || reason != "" || strings.Count(err.Error(), "DUQ_TELEGRAM_API_URL") != 1 {
		t.Errorf("Install.Credential.Check without DUQ_TELEGRAM_API_URL = %q, %v; want \"\" and an error that names it once", reason, err)
	}
}

// received is what a run of Receive gave: the error it returned, what reached accept, the methods in their order with
// accept among them, the calls, and what the channel logged.
type received struct {
	err      error
	accepted []channel.Inbound
	events   []string
	calls    []call
	logged   string
}

// receive runs Receive while Telegram delivers updates by the first getUpdates and none by the second, which ends the
// run, and answers every other call by answer, or as Telegram acknowledges a press when answer is nil; accept returns
// refusal.
func receive(t *testing.T, refusal error, answer func(method string) (int, string), updates ...telego.Update) received {
	t.Helper()
	if answer == nil {
		answer = func(string) (int, string) { return http.StatusOK, acknowledged }
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	polls := updatesOf(t, updates...)
	var mu sync.Mutex
	var r received
	asked := 0
	c, rec := recording(t, func(method string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		r.events = append(r.events, method)
		if method != "getUpdates" {
			return answer(method)
		}
		if asked++; asked == 2 {
			cancel()
		}
		return polls(method)
	})
	var logged strings.Builder
	c.log = slog.New(slog.NewJSONHandler(&logged, nil))
	r.err = c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		mu.Lock()
		defer mu.Unlock()
		r.events = append(r.events, "accept")
		r.accepted = append(r.accepted, m)
		return refusal
	})
	r.calls = rec.Calls()
	r.logged = logged.String()
	return r
}

// press is the update 55, the owner's press q9 on a button whose callback data is data, in the private chat.
func press(data string) telego.Update {
	return telego.Update{UpdateID: 55, CallbackQuery: &telego.CallbackQuery{
		ID:      "q9",
		From:    telego.User{ID: sender},
		Data:    data,
		Message: &telego.Message{MessageID: 99, Date: 1, Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate}},
	}}
}

func TestReceiveHandsAPressToTheCoreAndAcknowledgesItAfter(t *testing.T) {
	t.Parallel()
	privateMsg := &telego.Message{MessageID: 100, Date: 1, Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate}}
	groupMsg := &telego.Message{MessageID: 101, Date: 1, Chat: telego.Chat{ID: -100, Type: telego.ChatTypeGroup, Title: "Team"}}
	channelMsg := &telego.Message{MessageID: 102, Date: 1, Chat: telego.Chat{ID: -1001, Type: telego.ChatTypeChannel}}
	tooOld := func(string) (int, string) {
		return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: query is too old and response timeout expired or query ID is invalid"}`
	}
	failed := func(string) (int, string) {
		return http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`
	}
	ignored := func(cq *telego.CallbackQuery) telego.Update { return telego.Update{UpdateID: 55, CallbackQuery: cq} }
	handed := []string{"getUpdates", "accept", "answerCallbackQuery", "getUpdates"}
	passed := []string{"getUpdates", "getUpdates"}
	for _, c := range []struct {
		name    string
		update  telego.Update
		refusal error
		// answer answers every call but getUpdates; nil answers as Telegram acknowledges a press.
		answer   func(method string) (int, string)
		accepted []channel.Inbound
		events   []string
		// ended is what the error of Receive holds; empty for a run that ends with the context.
		ended string
		// logged is what the log holds once; empty for nothing.
		logged string
	}{
		{name: "Pipeline_A_press_is_handed_over_under_the_identifier_of_its_callback_query", update: press("ap:7-1:1"), events: handed,
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-1", Approved: true}, ChatKind: "private", Addressed: true}}},
		{name: "reject", update: press("ap:7-2:0"), events: handed,
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-2", Approved: false}, ChatKind: "private", Addressed: true}}},
		// Pipeline: Telegram hands a press on a choice to the core.
		// Pipeline: A pressed choice arrives with the identifier it was sent with.
		{name: "choice", update: press("ch:engine:claude"), events: handed,
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ChoicePress{ID: "engine:claude"}, ChatKind: "private", Addressed: true}}},
		// Pipeline: A press acknowledged too late is still taken.
		{name: "acknowledged_too_late", update: press("ap:7-1:1"), answer: tooOld, events: handed,
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-1", Approved: true}, ChatKind: "private", Addressed: true}}},
		// Pipeline: A press the application did not accept is not confirmed to the platform.
		{name: "not_accepted", update: press("ap:7-2:0"), refusal: errors.New("journal down"), events: []string{"getUpdates", "accept"},
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-2", Approved: false}, ChatKind: "private", Addressed: true}}, ended: "journal down"},
		{name: "Pipeline_A_press_whose_acknowledgement_fails_is_confirmed_and_the_failure_logged", update: press("ap:7-1:1"), answer: failed,
			events: handed, logged: `"level":"ERROR","msg":"telegram press not acknowledged"`,
			accepted: []channel.Inbound{{ID: "press/q9", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-1", Approved: true}, ChatKind: "private", Addressed: true}}},
		{name: "group_chat", update: ignored(&telego.CallbackQuery{ID: "1", From: telego.User{ID: sender}, Message: groupMsg, Data: "ap:7-1:1"}), events: handed,
			accepted: []channel.Inbound{{ID: "press/1", Sender: "4242", Address: "-100", Press: channel.ApprovalPress{ID: "7-1", Approved: true}, ChatKind: "group", ChatTitle: "Team", Addressed: true}}},
		{name: "channel_chat", update: ignored(&telego.CallbackQuery{ID: "1b", From: telego.User{ID: sender}, Message: channelMsg, Data: "ap:7-1:1"}), events: passed},
		{name: "missing_message", update: ignored(&telego.CallbackQuery{ID: "2", From: telego.User{ID: sender}, Data: "ap:7-1:1"}), events: passed},
		{name: "unknown_prefix", update: ignored(&telego.CallbackQuery{ID: "4", From: telego.User{ID: sender}, Message: privateMsg, Data: "other:7-1:1"}), events: passed},
		{name: "missing_choice", update: ignored(&telego.CallbackQuery{ID: "5", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap:7-1"}), events: passed},
		{name: "invalid_choice", update: ignored(&telego.CallbackQuery{ID: "6", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap:7-1:2"}), events: passed},
		{name: "empty_id", update: ignored(&telego.CallbackQuery{ID: "7", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap::1"}), events: passed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := receive(t, c.refusal, c.answer, c.update)
			if c.ended == "" && !errors.Is(r.err, context.Canceled) || c.ended != "" && (r.err == nil || !strings.Contains(r.err.Error(), c.ended)) {
				t.Errorf("Receive returned %v; want an error that holds %q, or the error of its context for none", r.err, c.ended)
			}
			if c.logged != "" && strings.Count(r.logged, c.logged) != 1 {
				t.Errorf("Receive logged %s; want %s once", r.logged, c.logged)
			}
			if !reflect.DeepEqual(r.accepted, c.accepted) || !reflect.DeepEqual(r.events, c.events) {
				t.Errorf("Receive gave accept %+v in the order %v; want %+v in the order %v", r.accepted, r.events, c.accepted, c.events)
			}
			if got, want := r.calls[0].body["allowed_updates"], decoded(t, `["message","edited_message","callback_query","message_reaction","my_chat_member"]`); !reflect.DeepEqual(got, want) {
				t.Errorf("Receive's getUpdates asked for allowed_updates %v; want %v", got, want)
			}
			for _, call := range r.calls {
				if call.method == "answerCallbackQuery" && call.body["callback_query_id"] != c.update.CallbackQuery.ID {
					t.Errorf("Receive's answerCallbackQuery named callback_query_id %v; want %q", call.body["callback_query_id"], c.update.CallbackQuery.ID)
				}
			}
			if last := r.calls[len(r.calls)-1]; c.ended == "" && (last.method != "getUpdates" || last.body["offset"] != float64(56)) {
				t.Errorf("Receive's last call is %s from %v; want getUpdates from %d", last.method, last.body["offset"], 56)
			}
		})
	}
}

func TestReceiveEndsWhenTelegramRejectsTheToken(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		c, r := recording(t, rejected(status))
		err := c.Receive(t.Context(), func(context.Context, channel.Inbound) error { return nil })
		if err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
			t.Errorf("Receive answered with %d returned %v; want an error that starts with %q", status, err, "the credential of the channel telegram: ")
		}
		if calls := r.Calls(); len(calls) != 1 {
			t.Errorf("Receive answered with %d made %d calls; want 1", status, len(calls))
		}
	}
}

// Pipeline: The message that carries the code is confirmed before its sender is returned.
func TestPairedConfirmsTheCodesMessageByAskingForOneUpdate(t *testing.T) {
	t.Parallel()
	c, r := recording(t, updatesOf(t, privateMessage(9, sender, "/start K7PQ2MXA", commandEntity(0, 6))))
	peer, err := c.Paired(t.Context(), "K7PQ2MXA")
	if err != nil {
		t.Fatalf("Paired(%q) = %v; want nil", "K7PQ2MXA", err)
	}
	if want := (channel.Peer{ExternalID: "4242", Address: "4242", Name: "Owner"}); peer != want {
		t.Errorf("Paired(%q) = %+v; want %+v", "K7PQ2MXA", peer, want)
	}
	calls := r.Calls()
	if len(calls) != 2 || calls[0].body["timeout"] != float64(50) ||
		calls[1].body["offset"] != float64(10) || calls[1].body["limit"] != float64(1) || calls[1].body["timeout"] != nil {
		t.Errorf("Paired made the calls %+v; want a long poll of DUQ_TELEGRAM_POLL_TIMEOUT, then a confirming getUpdates from 10 for one update that does not wait", calls)
	}
}

// failing answers the call number failed, counted from 1, as a server error of Telegram and every other call by answer.
func failing(failed int, answer func(method string) (int, string)) func(string) (int, string) {
	var mu sync.Mutex
	asked := 0
	return func(method string) (int, string) {
		mu.Lock()
		asked++
		fails := asked == failed
		mu.Unlock()
		if fails {
			return http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`
		}
		return answer(method)
	}
}

func TestAFailedGetUpdatesOfThePairingIsAskedAgain(t *testing.T) {
	t.Parallel()
	const code = "K7PQ2MXA"
	for _, c := range []struct {
		name string
		// failed is the number of the getUpdates that fails, counted from 1.
		failed int
	}{
		{name: "Pipeline_A_failed_poll_of_the_pairing_is_asked_again", failed: 1},
		{name: "Pipeline_A_failed_confirmation_of_the_pairing_is_asked_again", failed: 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, r := recording(t, failing(c.failed, updatesOf(t, privateMessage(9, sender, code, nil))))
				started := time.Now()
				peer, err := ch.Paired(t.Context(), code)
				if want := (channel.Peer{ExternalID: "4242", Address: "4242", Name: "Owner"}); err != nil || peer != want {
					t.Fatalf("Paired(%q) = %+v, %v; want %+v, nil", code, peer, err, want)
				}
				calls := r.Calls()
				if len(calls) != 3 || !reflect.DeepEqual(calls[c.failed].body, calls[c.failed-1].body) || time.Since(started) == 0 {
					t.Errorf("Paired made the calls %+v within %v; want three, the call %d made again as it was after a pause", calls, time.Since(started), c.failed)
				}
			})
		})
	}
}

func TestPipelineARejectedTokenEndsThePairing(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		c, r := recording(t, rejected(status))
		_, err := c.Paired(t.Context(), "K7PQ2MXA")
		if err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
			t.Errorf("Paired answered with %d returned %v; want an error that starts with %q", status, err, "the credential of the channel telegram: ")
		}
		if calls := r.Calls(); len(calls) != 1 {
			t.Errorf("Paired answered with %d made %d calls; want 1", status, len(calls))
		}
	}
}

func TestPipelineAFailedPollOfTheReceivingIsAskedAgainFromTheSameOffset(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		delivered := failing(1, updatesOf(t, privateMessage(9, sender, "hello", nil)))
		var mu sync.Mutex
		asked := 0
		c, r := recording(t, func(method string) (int, string) {
			mu.Lock()
			defer mu.Unlock()
			if asked++; asked == 3 {
				cancel()
			}
			return delivered(method)
		})
		var texts []string
		started := time.Now()
		err := c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
			texts = append(texts, m.Text)
			return nil
		})
		if !errors.Is(err, context.Canceled) || !slices.Equal(texts, []string{"hello"}) {
			t.Fatalf("Receive = %v and handed over %q; want the error of its context and %q", err, texts, []string{"hello"})
		}
		calls := r.Calls()
		if len(calls) != 3 || !reflect.DeepEqual(calls[1].body, calls[0].body) || time.Since(started) == 0 {
			t.Errorf("Receive made the calls %+v within %v; want three, the failed poll made again as it was after a pause", calls, time.Since(started))
		}
	})
}

// markdownOf returns the Markdown of the rich message of each of calls.
func markdownOf(t *testing.T, calls []call) []string {
	t.Helper()
	texts := make([]string, 0, len(calls))
	for _, c := range calls {
		message, ok := c.body["rich_message"].(map[string]any)
		if !ok {
			t.Fatalf("the call %+v sends no rich message; want one", c)
		}
		markdown, ok := message["markdown"].(string)
		if !ok {
			t.Fatalf("the rich message %v holds no Markdown; want it", message)
		}
		texts = append(texts, markdown)
	}
	return texts
}

// sent returns the Markdown of each rich message Send posts for text, asked for one message after another.
func sent(t *testing.T, text string) []string {
	t.Helper()
	c, r := recording(t, sentMessages())
	for part, more := 0, true; more; part++ {
		var err error
		if more, err = c.Send(t.Context(), "4242", text, part); err != nil {
			t.Fatalf("Send(%q, %q, %d) = %v; want nil", "4242", text, part, err)
		}
	}
	return markdownOf(t, r.Calls())
}

// Pipeline: A line break inside a paragraph is sent as a hard line break.
func TestALineBreakInsideAParagraphReachesTelegramAsALineBreak(t *testing.T) {
	t.Parallel()
	const text = "first\nsecond\n\n- item\n- item\n\n```\ncode\nmore\n```"
	const want = "first  \nsecond\n\n- item  \n- item\n\n```\ncode\nmore\n```"
	if got := sent(t, text); len(got) != 1 || got[0] != want {
		t.Errorf("Send(%q) sent the messages %q; want one, %q", text, got, want)
	}
	if got := draftOf(t, channel.Draft{Text: text + "\n\n"}); got != want+"\n\n" {
		t.Errorf("Draft(%q) sent %q; want %q", text+"\n\n", got, want+"\n\n")
	}
}

func TestPipelineTwoMessagesThatArriveUnderOneUpdateIdentifierAreTwoInputs(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	update := func(message int) telego.Update {
		return telego.Update{UpdateID: 7, Message: &telego.Message{
			MessageID: message, Date: 1, Text: "hello", From: &telego.User{ID: 5}, Chat: telego.Chat{ID: 5, Type: telego.ChatTypePrivate},
		}}
	}
	var mu sync.Mutex
	polls := [][]telego.Update{{update(41)}, {update(42)}}
	c, _ := recording(t, func(string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if len(polls) == 0 {
			cancel()
			return http.StatusOK, `{"ok":true,"result":[]}`
		}
		raw, err := json.Marshal(polls[0])
		if err != nil {
			t.Errorf("json.Marshal(%+v) = %v; want nil", polls[0], err)
		}
		polls = polls[1:]
		return http.StatusOK, `{"ok":true,"result":` + string(raw) + `}`
	})
	var ids []string
	err := c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		ids = append(ids, m.ID)
		return nil
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(ids, []string{"5/41", "5/42"}) {
		t.Errorf("Receive = %v and handed over the identifiers %q; want the error of its context and %q", err, ids, []string{"5/41", "5/42"})
	}
}

func TestTelegramCarriesSenderLanguageCodeOnPairingMessagesAndPresses(t *testing.T) {
	t.Parallel()
	const code = "K7PQ2MXA"
	pairUpd := telego.Update{UpdateID: 1, Message: &telego.Message{
		MessageID: 10, Date: 1, Text: code,
		From: &telego.User{ID: 4242, FirstName: "Owner", LanguageCode: "ru"},
		Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
	}}
	cPair, _ := recording(t, updatesOf(t, pairUpd))
	peer, err := cPair.Paired(t.Context(), code)
	if err != nil || peer.Language != "ru" {
		t.Fatalf("Paired() = %+v, %v; want Language=ru", peer, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	msgUpd := telego.Update{UpdateID: 2, Message: &telego.Message{
		MessageID: 11, Date: 1, Text: "привет",
		From: &telego.User{ID: 4242, FirstName: "Owner", LanguageCode: "ru"},
		Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
	}}
	pressUpd := telego.Update{UpdateID: 3, CallbackQuery: &telego.CallbackQuery{
		ID:   "q1",
		From: telego.User{ID: 4242, FirstName: "Owner", LanguageCode: "en"},
		Data: "ap:a1:1",
		Message: &telego.Message{
			MessageID: 12,
			Chat:      telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
		},
	}}
	var mu sync.Mutex
	polls := [][]telego.Update{{msgUpd, pressUpd}}
	cRecv, _ := recording(t, func(method string) (int, string) {
		if method == "answerCallbackQuery" {
			return http.StatusOK, `{"ok":true,"result":true}`
		}
		mu.Lock()
		defer mu.Unlock()
		if len(polls) == 0 {
			cancel()
			return http.StatusOK, `{"ok":true,"result":[]}`
		}
		raw, marshalErr := json.Marshal(polls[0])
		if marshalErr != nil {
			t.Errorf("json.Marshal(%+v) = %v; want nil", polls[0], marshalErr)
		}
		polls = polls[1:]
		return http.StatusOK, `{"ok":true,"result":` + string(raw) + `}`
	})
	var langs []string
	if recvErr := cRecv.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		langs = append(langs, m.Language)
		return nil
	}); !errors.Is(recvErr, context.Canceled) {
		t.Errorf("Receive = %v; want %v", recvErr, context.Canceled)
	}
	if !slices.Equal(langs, []string{"ru", "en"}) {
		t.Errorf("Receive handed over Language tags %q; want [ru en]", langs)
	}
}

func TestReceiveLocationVenueAndEditedLiveLocation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	updates := []telego.Update{
		{
			UpdateID: 10,
			Message: &telego.Message{
				MessageID: 21, Date: 1,
				From:     &telego.User{ID: 4242, FirstName: "Owner"},
				Chat:     telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
				Location: &telego.Location{Latitude: -23.5505, Longitude: -46.6333, HorizontalAccuracy: 14.5, LivePeriod: 900},
			},
		},
		{
			UpdateID: 11,
			EditedMessage: &telego.Message{
				MessageID: 21, Date: 1, EditDate: 2,
				From:     &telego.User{ID: 4242, FirstName: "Owner"},
				Chat:     telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
				Location: &telego.Location{Latitude: -23.5510, Longitude: -46.6340, HorizontalAccuracy: 9.0, LivePeriod: 900},
			},
		},
		{
			UpdateID: 12,
			EditedMessage: &telego.Message{
				MessageID: 22, Date: 1, EditDate: 2, Text: "ordinary text edit ignored",
				From: &telego.User{ID: 4242, FirstName: "Owner"},
				Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
			},
		},
		{
			UpdateID: 13,
			EditedMessage: &telego.Message{
				MessageID: 23, Date: 1, EditDate: 2,
				From:     &telego.User{ID: 4242, FirstName: "ChannelPost"},
				Chat:     telego.Chat{ID: -100999, Type: telego.ChatTypeChannel},
				Location: &telego.Location{Latitude: 1, Longitude: 2},
			},
		},
		{
			UpdateID: 14,
			Message: &telego.Message{
				MessageID: 24, Date: 1,
				From: &telego.User{ID: 4242, FirstName: "Owner"},
				Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
				Venue: &telego.Venue{
					Location: telego.Location{Latitude: -27.5954, Longitude: -48.5480, HorizontalAccuracy: 5},
					Title:    "Mercado Público",
					Address:  "Centro, Florianópolis",
				},
			},
		},
	}
	var mu sync.Mutex
	polls := [][]telego.Update{updates}
	cRecv, _ := recording(t, func(_ string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if len(polls) == 0 {
			cancel()
			return http.StatusOK, `{"ok":true,"result":[]}`
		}
		raw, err := json.Marshal(polls[0])
		if err != nil {
			t.Errorf("json.Marshal = %v", err)
		}
		polls = polls[1:]
		return http.StatusOK, `{"ok":true,"result":` + string(raw) + `}`
	})
	var got []channel.Inbound
	if err := cRecv.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		got = append(got, m)
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(got) = %d; want 3 (pin, live edit, venue): %+v", len(got), got)
	}
	if got[0].ID != "4242/21" || got[0].Location == nil || !got[0].Location.Live || got[0].Location.LiveEdit || got[0].Location.Latitude != -23.5505 {
		t.Errorf("got[0] = %+v, loc=%+v", got[0], got[0].Location)
	}
	if got[1].ID != "4242/21/live:11" || got[1].Location == nil || !got[1].Location.Live || !got[1].Location.LiveEdit || got[1].Location.Latitude != -23.5510 {
		t.Errorf("got[1] = %+v, loc=%+v", got[1], got[1].Location)
	}
	if got[2].ID != "4242/24" || got[2].Location == nil || got[2].Location.Title != "Mercado Público" || got[2].Location.Address != "Centro, Florianópolis" {
		t.Errorf("got[2] = %+v, loc=%+v", got[2], got[2].Location)
	}
}
