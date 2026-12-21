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
		t.Fatal(err)
	}
	ch, ok := c.(*Channel)
	if !ok {
		t.Fatalf("the adapter built %T, want *Channel", c)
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

func TestACheckThatCannotReachTelegramNamesTheCallWithoutTheToken(t *testing.T) {
	t.Parallel()
	err := unreachable(t).Check(t.Context())
	if err == nil || !strings.HasPrefix(err.Error(), "telegram getMe: ") || strings.Contains(err.Error(), credential) {
		t.Fatalf("Check returned %v, want an error that starts with %q and holds no token", err, "telegram getMe: ")
	}
}

func TestATextlessPrivateMessageIsHandedOverWithAnEmptyText(t *testing.T) {
	t.Parallel()
	got := receive(t, nil, nil, privateMessage(7, sender, "", nil))
	if want := []channel.Inbound{{ID: "7", Sender: "4242", Address: "4242"}}; got.err != nil || !reflect.DeepEqual(got.accepted, want) {
		t.Fatalf("Receive returned %v and accept got %+v, want %+v", got.err, got.accepted, want)
	}
	got.confirmed(t, 8)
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
		{"bare start", "/start", commandEntity(0, 6), "start", nil},
		{"start with the bot's username", "/start@duq_bot", commandEntity(0, 14), "start", nil},
		{"start with the bot's username and text", "/start@duq_bot hello", commandEntity(0, 14), "start", []string{"hello"}},
		{"start with text", "/start hello", commandEntity(0, 6), "start", []string{"hello"}},
		{"start with a deep link parameter", "/start K7PQ2MXA", commandEntity(0, 6), "start", []string{"K7PQ2MXA"}},
		{"another command", "/help", commandEntity(0, 5), "help", nil},
		{"start without an entity", "/start", nil, "", nil},
		{"slash without an entity", "/notacommand", nil, "", nil},
		{"command not at offset 0", "hi /start", commandEntity(3, 6), "", nil},
		{"plain text", "hello", nil, "", nil},
		{"entity longer than the text", "/start", commandEntity(0, 9), "", nil},
		{"entity of no length", "/start", commandEntity(0, 0), "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := receive(t, nil, nil, privateMessage(7, sender, c.text, c.entities))
			if r.err != nil || len(r.accepted) != 1 {
				t.Fatalf("Receive returned %v and accept got %+v, want one message", r.err, r.accepted)
			}
			if got := r.accepted[0]; got.Text != c.text || got.Command != c.want || !slices.Equal(got.Words, c.words) {
				t.Fatalf("accept got the text %q with the command %q and the words %q, want %q with %q and %q", got.Text, got.Command, got.Words, c.text, c.want, c.words)
			}
		})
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
		t.Fatal(err)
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

func TestAMessageCarriesTheCodeAsAStartCommandOrAsItself(t *testing.T) {
	t.Parallel()
	const code, other = "K7PQ2MXA", 7
	for _, c := range []struct {
		text     string
		entities []telego.MessageEntity
		carries  bool
	}{
		{"/start K7PQ2MXA", commandEntity(0, 6), true},
		{"/start@duq_bot K7PQ2MXA", commandEntity(0, 14), true},
		{"K7PQ2MXA", nil, true},
		{"/start", commandEntity(0, 6), false},
		{"/start K7PQ2MXA", nil, false},
		{"k7pq2mxa", nil, false},
		{"hello K7PQ2MXA", nil, false},
	} {
		ch, _ := recording(t, updatesOf(t, privateMessage(9, sender, c.text, c.entities), privateMessage(10, other, code, nil)))
		peer, err := ch.Paired(t.Context(), code)
		if err != nil {
			t.Fatal(err)
		}
		if got := peer.ExternalID == strconv.Itoa(sender); got != c.carries {
			t.Errorf("the message %q with %v carries the code: %v, want %v", c.text, c.entities, got, c.carries)
		}
	}
}

func TestTheTelegramLinkNamesTheBotAndTheCode(t *testing.T) {
	t.Parallel()
	ch, _ := recording(t, func(string) (int, string) {
		return http.StatusOK, bot
	})
	link, err := ch.Link(t.Context(), "K7PQ2MXA")
	if err != nil || link != "https://t.me/duq_bot?start=K7PQ2MXA" {
		t.Fatalf("Link returned %q, %v, want the start link of the bot for the code", link, err)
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

// newFrom returns the error of building the channel through the adapter from the variables vars and the credential.
func newFrom(vars map[string]string) error {
	_, err := newThrough(vars, unreachableTransport{})
	return err
}

// newThrough builds the channel through the adapter from the variables vars and the credential, its calls going
// through transport.
func newThrough(vars map[string]string, transport http.RoundTripper) (adapter.Checked, error) {
	return Adapter().New(lookupOf(vars), credential, transport, slog.New(slog.DiscardHandler))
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
		t.Fatal(err)
	}
	if calls := r.Calls(); len(calls) != 1 || calls[0].path != "/bot"+credential+"/getMe" {
		t.Errorf("the calls are %+v, want getMe of the bot of the credential through the transport the adapter was given", calls)
	}
}

func TestTheAdapterNamesAnEmptyVariable(t *testing.T) {
	t.Parallel()
	for key := range validVariables() {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			vars[key] = ""
			err := newFrom(vars)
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
			err := newFrom(vars)
			if err == nil || !strings.HasPrefix(err.Error(), key+": ") {
				t.Fatalf("New returned %v, want an error that starts with the variable", err)
			}
		})
	}
}

func TestTheAdapterRefusesANumberNotAboveZero(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"DUQ_TELEGRAM_POLL_TIMEOUT", "DUQ_TELEGRAM_POLL_GRACE", "DUQ_TELEGRAM_DRAFTS_SHORT", "DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS",
		"DUQ_TELEGRAM_DRAFTS_LONG", "DUQ_TELEGRAM_DRAFTS_LONG_SECONDS",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			vars := validVariables()
			vars[key] = "0"
			err := newFrom(vars)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("New returned %v, want an error that names %s", err, key)
			}
		})
	}
}

func TestACredentialNotOfATokensFormIsNamedAsTheChannelsCredentialWithoutARefusal(t *testing.T) {
	t.Parallel()
	_, err := Adapter().New(lookupOf(validVariables()), "abc", unreachableTransport{}, slog.New(slog.DiscardHandler))
	if err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") || errors.Is(err, errRefused) {
		t.Fatalf("New returned %v, want an error that names the credential of the channel telegram, not refused by a platform it did not ask", err)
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
		t.Fatal(err)
	}
	if err := ch.Check(t.Context()); !errors.Is(err, errRefused) || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
		t.Fatalf("Check returned %v, want an error that names the credential of the channel telegram", err)
	}
}

func TestPipelineARefusedCredentialIsToldApartFromAnAcceptedOne(t *testing.T) {
	t.Parallel()
	value := lookupOf(map[string]string{"DUQ_TELEGRAM_API_URL": "https://api.telegram.invalid"})
	known := &recorder{answer: func(string) (int, string) { return http.StatusOK, bot }}
	token := "123456:" + strings.Repeat("a", 35)

	reason, err := Adapter().Install.Credential.Check(t.Context(), token, value, &recorder{answer: rejected(http.StatusUnauthorized)})
	accepted, acceptedErr := Adapter().Install.Credential.Check(t.Context(), token, value, known)

	if err != nil || reason != tokenRefused {
		t.Errorf("the check of a token Telegram rejects = %q, %v; want %q, nil", reason, err, tokenRefused)
	}
	if acceptedErr != nil || accepted != "" {
		t.Errorf("the check of a token Telegram knows = %q, %v; want accepted, nil", accepted, acceptedErr)
	}
}

func TestTheCredentialCheckOfAnUnreachableTelegramIsAnError(t *testing.T) {
	t.Parallel()
	value := lookupOf(map[string]string{"DUQ_TELEGRAM_API_URL": "https://api.telegram.invalid"})

	reason, err := Adapter().Install.Credential.Check(t.Context(), "123456:"+strings.Repeat("a", 35), value, unreachableTransport{})

	if err == nil || reason != "" {
		t.Fatalf("Check = %q, %v; want an error", reason, err)
	}
}

func TestTheCredentialCheckNamesAnAbsentAddressOnce(t *testing.T) {
	t.Parallel()
	reason, err := Adapter().Install.Credential.Check(t.Context(), credential, lookupOf(nil), unreachableTransport{})
	if err == nil || reason != "" || strings.Count(err.Error(), "DUQ_TELEGRAM_API_URL") != 1 {
		t.Fatalf("Check = %q, %v; want an error that names DUQ_TELEGRAM_API_URL once", reason, err)
	}
}

// received is what a run of Receive gave: the error it returned, what reached accept, the methods in their order with
// accept among them, and the calls.
type received struct {
	err      error
	accepted []channel.Inbound
	events   []string
	calls    []call
}

// confirmed fails the test unless the last call is a getUpdates from offset, which confirms every update before it.
func (r received) confirmed(t *testing.T, offset int) {
	t.Helper()
	last := r.calls[len(r.calls)-1]
	if last.method != "getUpdates" || last.body["offset"] != float64(offset) {
		t.Errorf("the last call is %s from %v, want getUpdates from %d", last.method, last.body["offset"], offset)
	}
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
	r.err = c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		mu.Lock()
		defer mu.Unlock()
		r.events = append(r.events, "accept")
		r.accepted = append(r.accepted, m)
		return refusal
	})
	r.calls = rec.Calls()
	return r
}

func TestReceiveHandsAPressToTheCoreAndAcknowledgesItAfter(t *testing.T) {
	t.Parallel()
	r := receive(t, nil, nil, press(55, "ap:7-1:1"))
	want := []channel.Inbound{{ID: "55", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-1", Approved: true}}}
	if r.err != nil || !reflect.DeepEqual(r.accepted, want) {
		t.Errorf("Receive returned %v and accept got %+v, want %+v", r.err, r.accepted, want)
	}
	if want := []string{"getUpdates", "accept", "answerCallbackQuery", "getUpdates"}; !reflect.DeepEqual(r.events, want) {
		t.Errorf("the order is %v, want %v", r.events, want)
	}
	if got, want := r.calls[0].body["allowed_updates"], decoded(t, `["message","callback_query"]`); !reflect.DeepEqual(got, want) {
		t.Errorf("allowed_updates = %v, want %v", got, want)
	}
	if got := r.calls[1].body["callback_query_id"]; got != "cq-ap:7-1:1" {
		t.Errorf("callback_query_id = %v, want cq-ap:7-1:1", got)
	}
	r.confirmed(t, 56)
}

func TestReceiveTakesAPressAcknowledgedTooLate(t *testing.T) {
	t.Parallel()
	r := receive(t, nil, func(string) (int, string) {
		return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: query is too old and response timeout expired or query ID is invalid"}`
	}, press(55, "ap:7-1:1"))
	if r.err != nil || len(r.accepted) != 1 {
		t.Errorf("Receive returned %v and accept was called %d times, want nil and 1", r.err, len(r.accepted))
	}
	r.confirmed(t, 56)
}

func TestARejectPressIsHandedAsNotApproved(t *testing.T) {
	t.Parallel()
	r := receive(t, nil, nil, press(56, "ap:7-2:0"))
	want := []channel.Inbound{{ID: "56", Sender: "4242", Address: "4242", Press: channel.ApprovalPress{ID: "7-2", Approved: false}}}
	if r.err != nil || !reflect.DeepEqual(r.accepted, want) {
		t.Errorf("Receive returned %v and accept got %+v, want %+v", r.err, r.accepted, want)
	}
	if want := []string{"getUpdates", "accept", "answerCallbackQuery", "getUpdates"}; !reflect.DeepEqual(r.events, want) {
		t.Errorf("the order is %v, want %v", r.events, want)
	}
	r.confirmed(t, 57)
}

func TestAPressTheCoreDidNotAcceptIsNotAcknowledged(t *testing.T) {
	t.Parallel()
	boom := errors.New("journal down")
	r := receive(t, boom, nil, press(56, "ap:7-2:0"))
	if !errors.Is(r.err, boom) {
		t.Fatalf("Receive returned %v, want %v", r.err, boom)
	}
	if want := []string{"getUpdates", "accept"}; !reflect.DeepEqual(r.events, want) {
		t.Fatalf("the order is %v, want %v: neither acknowledged nor confirmed", r.events, want)
	}
}

func TestReceiveIgnoresInvalidOrNonPrivateCallbackQueries(t *testing.T) {
	t.Parallel()
	privateMsg := &telego.Message{MessageID: 100, Date: 1, Chat: telego.Chat{ID: sender, Type: telego.ChatTypePrivate}}
	groupMsg := &telego.Message{MessageID: 101, Date: 1, Chat: telego.Chat{ID: -100, Type: telego.ChatTypeGroup}}
	for _, tc := range []struct {
		name string
		cq   *telego.CallbackQuery
	}{
		{"group chat", &telego.CallbackQuery{ID: "1", From: telego.User{ID: sender}, Message: groupMsg, Data: "ap:7-1:1"}},
		{"missing message", &telego.CallbackQuery{ID: "2", From: telego.User{ID: sender}, Data: "ap:7-1:1"}},
		{"missing sender", &telego.CallbackQuery{ID: "3", Message: privateMsg, Data: "ap:7-1:1"}},
		{"unknown prefix", &telego.CallbackQuery{ID: "4", From: telego.User{ID: sender}, Message: privateMsg, Data: "other:7-1:1"}},
		{"missing choice", &telego.CallbackQuery{ID: "5", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap:7-1"}},
		{"invalid choice", &telego.CallbackQuery{ID: "6", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap:7-1:2"}},
		{"empty id", &telego.CallbackQuery{ID: "7", From: telego.User{ID: sender}, Message: privateMsg, Data: "ap::1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := receive(t, nil, nil, telego.Update{UpdateID: 70, CallbackQuery: tc.cq})
			if want := []string{"getUpdates", "getUpdates"}; r.err != nil || !reflect.DeepEqual(r.events, want) {
				t.Fatalf("Receive returned %v after %v, want nil after %v", r.err, r.events, want)
			}
			r.confirmed(t, 71)
		})
	}
}

func TestReceiveEndsOnAnotherErrorOfTheAcknowledgement(t *testing.T) {
	t.Parallel()
	r := receive(t, nil, func(string) (int, string) {
		return http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`
	}, press(57, "ap:7-1:1"))
	if r.err == nil || !strings.Contains(r.err.Error(), "answerCallbackQuery") {
		t.Fatalf("Receive returned %v, want the error of answerCallbackQuery", r.err)
	}
	if want := []string{"getUpdates", "accept", "answerCallbackQuery"}; !reflect.DeepEqual(r.events, want) {
		t.Fatalf("the order is %v, want %v: the press not confirmed", r.events, want)
	}
}

func TestReceiveEndsWhenTelegramRejectsTheToken(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		c, r := recording(t, rejected(status))
		err := c.Receive(t.Context(), func(context.Context, channel.Inbound) error { return nil })
		if err == nil || !strings.HasPrefix(err.Error(), "the credential of the channel telegram: ") {
			t.Errorf("Receive answered with %d returned %v, want an error that names the credential", status, err)
		}
		if calls := r.Calls(); len(calls) != 1 {
			t.Errorf("Receive answered with %d made %d calls, want 1", status, len(calls))
		}
	}
}

func TestPairedConfirmsTheCodesMessageByAskingForOneUpdate(t *testing.T) {
	t.Parallel()
	c, r := recording(t, updatesOf(t, privateMessage(9, sender, "/start K7PQ2MXA", commandEntity(0, 6))))
	peer, err := c.Paired(t.Context(), "K7PQ2MXA")
	if err != nil {
		t.Fatal(err)
	}
	if want := (channel.Peer{ExternalID: "4242", Address: "4242", Name: "Owner"}); peer != want {
		t.Errorf("Paired returned %+v, want %+v", peer, want)
	}
	calls := r.Calls()
	if len(calls) != 2 || calls[0].body["timeout"] != float64(50) ||
		calls[1].body["offset"] != float64(10) || calls[1].body["limit"] != float64(1) || calls[1].body["timeout"] != nil {
		t.Fatalf("the calls are %+v, want a long poll of DUQ_TELEGRAM_POLL_TIMEOUT, then a confirming getUpdates from 10 for one update that does not wait", calls)
	}
}

// markdownOf returns the Markdown of the rich message of each of calls.
func markdownOf(t *testing.T, calls []call) []string {
	t.Helper()
	texts := make([]string, 0, len(calls))
	for _, c := range calls {
		message, ok := c.body["rich_message"].(map[string]any)
		if !ok {
			t.Fatalf("the call %+v sends no rich message", c)
		}
		markdown, ok := message["markdown"].(string)
		if !ok {
			t.Fatalf("the rich message %v holds no Markdown", message)
		}
		texts = append(texts, markdown)
	}
	return texts
}

// sent returns the Markdown of each rich message Send posts for text.
func sent(t *testing.T, text string) []string {
	t.Helper()
	c, r := recording(t, sentMessages())
	if err := c.Send(t.Context(), "4242", text); err != nil {
		t.Fatal(err)
	}
	return markdownOf(t, r.Calls())
}

func TestALineBreakInsideAParagraphReachesTelegramAsALineBreak(t *testing.T) {
	t.Parallel()
	const text = "first\nsecond\n\n- item\n- item\n\n```\ncode\nmore\n```"
	const want = "first  \nsecond\n\n- item  \n- item\n\n```\ncode\nmore\n```"
	if got := sent(t, text); len(got) != 1 || got[0] != want {
		t.Fatalf("the messages are %q, want %q", got, want)
	}
	if got := draftOf(t, channel.Draft{Text: text}); got != want {
		t.Fatalf("the draft is %q, want %q", got, want)
	}
}
