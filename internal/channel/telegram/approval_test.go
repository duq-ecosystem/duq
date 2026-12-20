package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newWithTransport(t *testing.T, rt http.RoundTripper) *Channel {
	t.Helper()
	c, err := New(Config{
		Token:       "1:" + strings.Repeat("a", 35),
		APIURL:      "http://bot-api.invalid",
		PollTimeout: 50 * time.Second,
		PollGrace:   10 * time.Second,
		DraftLimits: limits,
		Transport:   rt,
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func apiResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func TestSendApprovalPostsCardWithInlineButtons(t *testing.T) {
	t.Parallel()
	var gotMethod string
	var gotBody map[string]any
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode request body %s: %v", raw, err)
		}
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":99,"date":1,"chat":{"id":4242,"type":"private"}}}`), nil
	}))

	msgID, err := c.SendApproval(context.Background(), "4242", channel.ApprovalCard{
		ID:          "7-1",
		Tool:        "delete_note",
		Description: "Deletes a note permanently",
		Arguments:   `{"path":"old.md"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if msgID != "99" {
		t.Fatalf("SendApproval returned message ID %q, want %q", msgID, "99")
	}
	if gotMethod != "sendMessage" {
		t.Fatalf("method = %q, want sendMessage", gotMethod)
	}
	if got := gotBody["chat_id"]; got != float64(4242) {
		t.Errorf("chat_id = %v, want 4242", got)
	}
	if _, hasParseMode := gotBody["parse_mode"]; hasParseMode {
		t.Errorf("parse_mode was set: %v; want entities without parse_mode", gotBody["parse_mode"])
	}
	wantText := "delete_note\nDeletes a note permanently\n\n{\"path\":\"old.md\"}"
	if got := gotBody["text"]; got != wantText {
		t.Errorf("text = %q, want %q", got, wantText)
	}
	wantEntities := []any{
		map[string]any{"type": "bold", "offset": float64(0), "length": float64(len("delete_note"))},
		map[string]any{"type": "pre", "offset": float64(len("delete_note\nDeletes a note permanently\n\n")), "length": float64(len(`{"path":"old.md"}`)), "language": "json"},
	}
	if !reflect.DeepEqual(gotBody["entities"], wantEntities) {
		t.Errorf("entities = %#v, want %#v", gotBody["entities"], wantEntities)
	}
	wantMarkup := map[string]any{
		"inline_keyboard": []any{
			[]any{
				map[string]any{"text": "Approve", "callback_data": "ap:7-1:1"},
				map[string]any{"text": "Reject", "callback_data": "ap:7-1:0"},
			},
		},
	}
	if !reflect.DeepEqual(gotBody["reply_markup"], wantMarkup) {
		t.Errorf("reply_markup = %#v, want %#v", gotBody["reply_markup"], wantMarkup)
	}
}

func TestSendApprovalOmitsEmptyDescriptionAndComputesUTF16Offsets(t *testing.T) {
	t.Parallel()
	var gotBody map[string]any
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode request body %s: %v", raw, err)
		}
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":100,"date":1,"chat":{"id":4242,"type":"private"}}}`), nil
	}))

	if _, err := c.SendApproval(context.Background(), "4242", channel.ApprovalCard{
		ID:        "8-1",
		Tool:      "tool_🗑",
		Arguments: `{"a":1}`,
	}); err != nil {
		t.Fatal(err)
	}
	wantText := "tool_🗑\n\n{\"a\":1}"
	if got := gotBody["text"]; got != wantText {
		t.Errorf("text = %q, want %q", got, wantText)
	}
	// "tool_" is 5 UTF-16 code units, "🗑" is 2 UTF-16 code units, "\n\n" is 2 UTF-16 code units.
	wantEntities := []any{
		map[string]any{"type": "bold", "offset": float64(0), "length": float64(7)},
		map[string]any{"type": "pre", "offset": float64(9), "length": float64(7), "language": "json"},
	}
	if !reflect.DeepEqual(gotBody["entities"], wantEntities) {
		t.Errorf("entities = %#v, want %#v", gotBody["entities"], wantEntities)
	}
}

func TestSendApprovalRejectsInvalidAddress(t *testing.T) {
	t.Parallel()
	if _, err := unreachable(t).SendApproval(context.Background(), "not-a-chat", channel.ApprovalCard{ID: "1-1", Tool: "x"}); err == nil {
		t.Fatal("SendApproval returned nil for an invalid chat address")
	}
}

func TestResolveApprovalRemovesInlineKeyboard(t *testing.T) {
	t.Parallel()
	var gotMethod string
	var gotBody map[string]any
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode request body %s: %v", raw, err)
		}
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":99,"date":1,"chat":{"id":4242,"type":"private"}}}`), nil
	}))

	if err := c.ResolveApproval(context.Background(), "4242", "99", channel.ApprovalApproved); err != nil {
		t.Fatal(err)
	}
	if gotMethod != "editMessageReplyMarkup" {
		t.Fatalf("method = %q, want editMessageReplyMarkup", gotMethod)
	}
	if got := gotBody["chat_id"]; got != float64(4242) {
		t.Errorf("chat_id = %v, want 4242", got)
	}
	if got := gotBody["message_id"]; got != float64(99) {
		t.Errorf("message_id = %v, want 99", got)
	}
	wantMarkup := map[string]any{"inline_keyboard": []any{}}
	if !reflect.DeepEqual(gotBody["reply_markup"], wantMarkup) {
		t.Errorf("reply_markup = %#v, want %#v", gotBody["reply_markup"], wantMarkup)
	}
}

func TestResolveApprovalTreatsNotModifiedAsNil(t *testing.T) {
	t.Parallel()
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return apiResponse(req, http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified: specified new message content and reply markup are exactly the same"}`), nil
	}))
	if err := c.ResolveApproval(context.Background(), "4242", "99", channel.ApprovalRejected); err != nil {
		t.Fatalf("ResolveApproval returned %v for message is not modified, want nil", err)
	}
}

func TestResolveApprovalPropagatesOtherErrors(t *testing.T) {
	t.Parallel()
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return apiResponse(req, http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message to edit not found"}`), nil
	}))
	if err := c.ResolveApproval(context.Background(), "4242", "99", channel.ApprovalUnanswered); err == nil {
		t.Fatal("ResolveApproval returned nil for message to edit not found")
	}
}

func TestResolveApprovalRejectsInvalidAddressOrMessageID(t *testing.T) {
	t.Parallel()
	c := unreachable(t)
	if err := c.ResolveApproval(context.Background(), "bad", "99", channel.ApprovalApproved); err == nil {
		t.Error("ResolveApproval returned nil for invalid chat address")
	}
	if err := c.ResolveApproval(context.Background(), "4242", "bad", channel.ApprovalApproved); err == nil {
		t.Error("ResolveApproval returned nil for invalid message identifier")
	}
}

func TestReceivePollsCallbackQueriesAndAnswersAfterAccept(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events []string
	var allowedUpdates []any
	var nextOffset float64
	polls := 0
	var answeredID string

	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		method := req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode %s body %s: %v", method, raw, err)
		}
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "getUpdates":
			polls++
			if polls == 1 {
				if v, ok := body["allowed_updates"].([]any); ok {
					allowedUpdates = v
				}
				return apiResponse(req, http.StatusOK, `{
					"ok": true,
					"result": [{
						"update_id": 55,
						"callback_query": {
							"id": "cq-55",
							"from": {"id": 4242, "is_bot": false, "first_name": "Owner"},
							"chat_instance": "ci",
							"data": "ap:7-1:1",
							"message": {
								"message_id": 99,
								"date": 1,
								"chat": {"id": 4242, "type": "private"}
							}
						}
					}]
				}`), nil
			}
			if v, ok := body["offset"].(float64); ok {
				nextOffset = v
			}
			cancel()
			return nil, context.Canceled
		case "answerCallbackQuery":
			events = append(events, "answer")
			if v, ok := body["callback_query_id"].(string); ok {
				answeredID = v
			}
			return apiResponse(req, http.StatusOK, `{"ok":true,"result":true}`), nil
		default:
			t.Errorf("unexpected method %q", method)
			return apiResponse(req, http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"unexpected"}`), nil
		}
	}))

	var got channel.Inbound
	err := c.Receive(ctx, func(_ context.Context, m channel.Inbound) error {
		mu.Lock()
		events = append(events, "accept")
		mu.Unlock()
		got = m
		return nil
	})
	if err != nil {
		t.Fatalf("Receive returned %v, want nil", err)
	}
	if want := []any{"message", "callback_query"}; !reflect.DeepEqual(allowedUpdates, want) {
		t.Errorf("allowed_updates = %#v, want %#v", allowedUpdates, want)
	}
	wantInbound := channel.Inbound{
		ID:       "55",
		Sender:   "4242",
		Address:  "4242",
		Approval: &channel.ApprovalPress{ID: "7-1", Approved: true},
	}
	if !reflect.DeepEqual(got, wantInbound) {
		t.Errorf("accept got %+v (Approval=%+v), want %+v (Approval=%+v)", got, got.Approval, wantInbound, wantInbound.Approval)
	}
	if want := []string{"accept", "answer"}; !reflect.DeepEqual(events, want) {
		t.Errorf("call order = %v, want %v", events, want)
	}
	if answeredID != "cq-55" {
		t.Errorf("callback_query_id = %q, want %q", answeredID, "cq-55")
	}
	if nextOffset != 56 {
		t.Errorf("next offset = %v, want 56", nextOffset)
	}
}

func TestTakeCallbackRejectChoiceAndUnconfirmedOnAcceptError(t *testing.T) {
	t.Parallel()
	update := telego.Update{
		UpdateID: 56,
		CallbackQuery: &telego.CallbackQuery{
			ID:   "cq-56",
			From: telego.User{ID: sender},
			Data: "ap:7-2:0",
			Message: &telego.Message{
				MessageID: 100,
				Date:      1,
				Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			},
		},
	}

	t.Run("accept error skips answerCallbackQuery", func(t *testing.T) {
		t.Parallel()
		answered := false
		c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			answered = true
			return apiResponse(req, http.StatusOK, `{"ok":true,"result":true}`), nil
		}))
		boom := errors.New("journal down")
		err := c.take(context.Background(), update, func(context.Context, channel.Inbound) error { return boom })
		if !errors.Is(err, boom) {
			t.Fatalf("take returned %v, want %v", err, boom)
		}
		if answered {
			t.Fatal("answerCallbackQuery was called despite accept failing")
		}
	})

	t.Run("reject choice sets Approved false", func(t *testing.T) {
		t.Parallel()
		answered := false
		c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			answered = true
			return apiResponse(req, http.StatusOK, `{"ok":true,"result":true}`), nil
		}))
		var got channel.Inbound
		if err := c.take(context.Background(), update, func(_ context.Context, m channel.Inbound) error {
			got = m
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		want := &channel.ApprovalPress{ID: "7-2", Approved: false}
		if !reflect.DeepEqual(got.Approval, want) {
			t.Errorf("Approval = %+v, want %+v", got.Approval, want)
		}
		if !answered {
			t.Error("answerCallbackQuery was not called")
		}
	})
}

func TestTakeIgnoresInvalidOrNonPrivateCallbackQueries(t *testing.T) {
	t.Parallel()
	privateMsg := &telego.Message{
		MessageID: 100,
		Date:      1,
		Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
	}
	groupMsg := &telego.Message{
		MessageID: 101,
		Date:      1,
		Chat:      telego.Chat{ID: -100, Type: telego.ChatTypeGroup},
	}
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
			c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				t.Errorf("unexpected Telegram call to %s", req.URL.Path)
				return apiResponse(req, http.StatusOK, `{"ok":true,"result":true}`), nil
			}))
			err := c.take(context.Background(), telego.Update{UpdateID: 70, CallbackQuery: tc.cq}, func(context.Context, channel.Inbound) error {
				t.Error("ignored callback query reached accept")
				return nil
			})
			if err != nil {
				t.Fatalf("take returned %v, want nil", err)
			}
		})
	}
}

func TestReceiveTakesPressAcknowledgedTooLate(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var nextOffset float64
	polls := 0

	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		method := req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode %s body %s: %v", method, raw, err)
		}
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "getUpdates":
			polls++
			if polls == 1 {
				return apiResponse(req, http.StatusOK, `{
					"ok": true,
					"result": [{
						"update_id": 55,
						"callback_query": {
							"id": "cq-55",
							"from": {"id": 4242, "is_bot": false, "first_name": "Owner"},
							"chat_instance": "ci",
							"data": "ap:7-1:1",
							"message": {
								"message_id": 99,
								"date": 1,
								"chat": {"id": 4242, "type": "private"}
							}
						}
					}]
				}`), nil
			}
			if v, ok := body["offset"].(float64); ok {
				nextOffset = v
			}
			cancel()
			return nil, context.Canceled
		case "answerCallbackQuery":
			return apiResponse(req, http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: query is too old and response timeout expired or query ID is invalid"}`), nil
		default:
			t.Errorf("unexpected method %q", method)
			return apiResponse(req, http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"unexpected"}`), nil
		}
	}))

	accepted := 0
	err := c.Receive(ctx, func(context.Context, channel.Inbound) error {
		accepted++
		return nil
	})
	if err != nil {
		t.Fatalf("Receive returned %v, want nil", err)
	}
	if accepted != 1 {
		t.Errorf("accept called %d times, want 1", accepted)
	}
	if nextOffset != 56 {
		t.Errorf("next offset = %v, want 56", nextOffset)
	}
}

func TestTakeCallbackFailsOnOtherAcknowledgementError(t *testing.T) {
	t.Parallel()
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return apiResponse(req, http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`), nil
	}))
	update := telego.Update{
		UpdateID: 57,
		CallbackQuery: &telego.CallbackQuery{
			ID:   "cq-57",
			From: telego.User{ID: sender},
			Data: "ap:7-1:1",
			Message: &telego.Message{
				MessageID: 99,
				Date:      1,
				Chat:      telego.Chat{ID: sender, Type: telego.ChatTypePrivate},
			},
		},
	}
	err := c.take(context.Background(), update, func(context.Context, channel.Inbound) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "answerCallbackQuery") {
		t.Fatalf("take returned %v, want the error of answerCallbackQuery", err)
	}
}

func TestSendApprovalSendsLongCardInPartsWithButtonsUnderTheLast(t *testing.T) {
	t.Parallel()
	var bodies []map[string]any
	c := newWithTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if method := req.URL.Path[strings.LastIndexByte(req.URL.Path, '/')+1:]; method != "sendMessage" {
			t.Errorf("method = %q, want sendMessage", method)
		}
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode request body %s: %v", raw, err)
		}
		bodies = append(bodies, body)
		id := 100 + len(bodies)
		return apiResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":`+strconv.Itoa(id)+`,"date":1,"chat":{"id":4242,"type":"private"}}}`), nil
	}))
	card := channel.ApprovalCard{
		ID:          "7-1",
		Tool:        "write_note",
		Description: "Writes a note",
		Arguments:   strings.Repeat(strings.Repeat("a", 99)+"\n", 50),
	}

	msgID, err := c.SendApproval(context.Background(), "4242", card)
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 {
		t.Fatalf("sendMessage called %d times, want 2", len(bodies))
	}
	var joined strings.Builder
	for i, body := range bodies {
		text, ok := body["text"].(string)
		if !ok {
			t.Fatalf("part %d has no text: %#v", i, body)
		}
		if n := units(text); n > 4096 {
			t.Errorf("part %d is %d UTF-16 code units, want at most 4096", i, n)
		}
		joined.WriteString(text)
	}
	if want := approvalCard(card).Text; joined.String() != want {
		t.Errorf("joined parts = %q, want the whole card %q", joined.String(), want)
	}
	if markup, ok := bodies[0]["reply_markup"]; ok {
		t.Errorf("first part has reply_markup %#v, want none", markup)
	}
	wantMarkup := map[string]any{
		"inline_keyboard": []any{
			[]any{
				map[string]any{"text": "Approve", "callback_data": "ap:7-1:1"},
				map[string]any{"text": "Reject", "callback_data": "ap:7-1:0"},
			},
		},
	}
	if !reflect.DeepEqual(bodies[1]["reply_markup"], wantMarkup) {
		t.Errorf("last part reply_markup = %#v, want %#v", bodies[1]["reply_markup"], wantMarkup)
	}
	if msgID != "102" {
		t.Errorf("SendApproval returned message ID %q, want %q", msgID, "102")
	}
}
