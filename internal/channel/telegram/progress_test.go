package telegram

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func progressAnswer() func(string) (int, string) {
	var mu sync.Mutex
	next := 100
	return func(method string) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "sendRichMessage":
			next++
			return http.StatusOK, `{"ok":true,"result":{"message_id":` + strconv.Itoa(next) + `,"date":1,"chat":{"id":4242,"type":"private"}}}`
		case "editMessageText":
			return http.StatusOK, `{"ok":true,"result":{"message_id":` + strconv.Itoa(next) + `,"date":1,"chat":{"id":4242,"type":"private"}}}`
		default:
			return http.StatusOK, acknowledged
		}
	}
}

func richTextOf(body map[string]any) string {
	rm, ok := body["rich_message"].(map[string]any)
	if !ok {
		return ""
	}
	md, ok := rm["markdown"].(string)
	if !ok {
		return ""
	}
	return md
}

// Pipeline: Telegram starts pins updates with throttling and finishes progress with unpin
func TestPipelineTelegramStartsPinsUpdatesWithThrottlingAndFinishesProgressWithUnpin(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, r := recording(t, progressAnswer())
		h, err := c.StartProgress(t.Context(), "4242", "Upload")
		if err != nil {
			t.Fatalf("StartProgress = %v; want nil", err)
		}
		if err := h.Update(t.Context(), channel.Progress{Current: 10, Total: 100}); err != nil {
			t.Fatalf("immediate Update = %v; want nil", err)
		}
		elapse(3 * time.Second)
		if err := h.Update(t.Context(), channel.Progress{Current: 50, Total: 100, RateBytesPerSec: 1024, ETA: 10 * time.Second}); err != nil {
			t.Fatalf("throttled Update = %v; want nil", err)
		}
		if err := h.Done(t.Context(), "Verified"); err != nil {
			t.Fatalf("Done = %v; want nil", err)
		}
		if err := h.Done(t.Context(), "Again"); err != nil {
			t.Fatalf("repeat Done = %v; want nil", err)
		}

		calls := r.Calls()
		wantMethods := []string{"sendRichMessage", "pinChatMessage", "editMessageText", "editMessageText", "unpinChatMessage"}
		if len(calls) != len(wantMethods) {
			t.Fatalf("got %d calls %+v; want %v", len(calls), calls, wantMethods)
		}
		for i, want := range wantMethods {
			if calls[i].method != want {
				t.Errorf("call[%d].method = %q; want %q", i, calls[i].method, want)
			}
		}
		if calls[0].body["disable_notification"] != true {
			t.Errorf("sendRichMessage disable_notification = %v; want true", calls[0].body["disable_notification"])
		}
		if calls[1].body["disable_notification"] != true {
			t.Errorf("pinChatMessage disable_notification = %v; want true", calls[1].body["disable_notification"])
		}
		if got := richTextOf(calls[2].body); !strings.Contains(got, "50%") {
			t.Errorf("update markdown = %q; want 50%%", got)
		}
		if got := richTextOf(calls[3].body); !strings.Contains(got, "✓ Upload") || !strings.Contains(got, "Verified") {
			t.Errorf("done markdown = %q; want ✓ Upload and Verified", got)
		}

		h2, err := c.StartProgress(t.Context(), "4242", "Sync")
		if err != nil {
			t.Fatalf("second StartProgress = %v; want nil", err)
		}
		if err := h2.Fail(t.Context(), "broken pipe"); err != nil {
			t.Fatalf("Fail = %v; want nil", err)
		}
		calls = r.Calls()
		if got := richTextOf(calls[len(calls)-2].body); !strings.Contains(got, "✗ Sync") || !strings.Contains(got, "broken pipe") {
			t.Errorf("fail markdown = %q; want ✗ Sync and broken pipe", got)
		}
		if calls[len(calls)-1].method != "unpinChatMessage" {
			t.Errorf("last method = %q; want unpinChatMessage", calls[len(calls)-1].method)
		}
	})
}

// Pipeline: Telegram skips duplicate progress text and respects 429 retry_after
func TestPipelineTelegramSkipsDuplicateProgressTextAndRespects429RetryAfter(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		edits := 0
		c, r := recording(t, func(method string) (int, string) {
			mu.Lock()
			defer mu.Unlock()
			switch method {
			case "sendRichMessage":
				return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":4242,"type":"private"}}}`
			case "editMessageText":
				edits++
				if edits == 2 {
					return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 10","parameters":{"retry_after":10}}`
				}
				return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":4242,"type":"private"}}}`
			default:
				return http.StatusOK, acknowledged
			}
		})

		h, err := c.StartProgress(t.Context(), "4242", "Backup")
		if err != nil {
			t.Fatalf("StartProgress = %v; want nil", err)
		}
		elapse(3 * time.Second)
		p := channel.Progress{Current: 20, Total: 100}
		if err := h.Update(t.Context(), p); err != nil {
			t.Fatalf("first Update = %v; want nil", err)
		}
		elapse(3 * time.Second)
		if err := h.Update(t.Context(), p); err != nil {
			t.Fatalf("duplicate Update = %v; want nil", err)
		}
		if got := len(r.Calls()); got != 3 {
			t.Fatalf("duplicate Update sent extra call; total calls=%d want 3", got)
		}
		// Trigger 429 retry_after=10.
		if err := h.Update(t.Context(), channel.Progress{Current: 40, Total: 100}); err == nil || errors.Is(err, channel.ErrRefused) {
			t.Fatalf("429 Update err = %v; want transient non-ErrRefused error", err)
		}
		elapse(5 * time.Second)
		if err := h.Update(t.Context(), channel.Progress{Current: 60, Total: 100}); err != nil {
			t.Fatalf("Update during retry_after hold = %v; want nil", err)
		}
		if got := len(r.Calls()); got != 4 {
			t.Fatalf("Update during retry_after hold sent extra call; total calls=%d want 4", got)
		}
		// Done bypasses retry_after hold and unpins.
		if err := h.Done(t.Context(), "Finished"); err != nil {
			t.Fatalf("Done bypassing retry_after = %v; want nil", err)
		}
		calls := r.Calls()
		if len(calls) != 6 || calls[4].method != "editMessageText" || calls[5].method != "unpinChatMessage" {
			t.Fatalf("after Done calls = %+v; want 6 ending with editMessageText and unpinChatMessage", calls)
		}
	})
}

// Pipeline: Telegram ignores pin and unpin failures and rejects invalid chat addresses
func TestPipelineTelegramIgnoresPinAndUnpinFailuresAndRejectsInvalidChatAddresses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cBadAddr, rBadAddr := recording(t, progressAnswer())
		if _, err := cBadAddr.StartProgress(t.Context(), "abc", "Upload"); !errors.Is(err, channel.ErrRefused) {
			t.Errorf("StartProgress(abc) = %v; want %v", err, channel.ErrRefused)
		}
		if calls := rBadAddr.Calls(); len(calls) != 0 {
			t.Errorf("StartProgress(abc) made calls %+v; want none", calls)
		}

		// Pin fails: StartProgress still succeeds, and Done skips unpinChatMessage.
		cNoPin, rNoPin := recording(t, func(method string) (int, string) {
			switch method {
			case "sendRichMessage":
				return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":4242,"type":"private"}}}`
			case "pinChatMessage":
				return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: not enough rights"}`
			case "editMessageText":
				return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`
			default:
				return http.StatusOK, acknowledged
			}
		})
		h, err := cNoPin.StartProgress(t.Context(), "4242", "Upload")
		if err != nil {
			t.Fatalf("StartProgress with pin error = %v; want nil", err)
		}
		if err := h.Done(t.Context(), "Done"); err != nil {
			t.Fatalf("Done with message-not-modified = %v; want nil", err)
		}
		for _, call := range rNoPin.Calls() {
			if call.method == "unpinChatMessage" {
				t.Errorf("unpinChatMessage called after pin failed")
			}
		}

		// Unpin fails: Done and Fail still succeed.
		cNoUnpin, rNoUnpin := recording(t, func(method string) (int, string) {
			switch method {
			case "sendRichMessage", "editMessageText":
				return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":4242,"type":"private"}}}`
			case "unpinChatMessage":
				return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message not pinned"}`
			default:
				return http.StatusOK, acknowledged
			}
		})
		h2, err := cNoUnpin.StartProgress(t.Context(), "4242", "Upload")
		if err != nil {
			t.Fatalf("StartProgress = %v; want nil", err)
		}
		if err := h2.Fail(t.Context(), "boom"); err != nil {
			t.Fatalf("Fail with unpin error = %v; want nil", err)
		}
		if calls := rNoUnpin.Calls(); len(calls) != 4 || calls[3].method != "unpinChatMessage" {
			t.Errorf("calls = %+v; want 4 ending with unpinChatMessage", calls)
		}

		// Send failure returns ErrRefused for 400.
		cSendErr, _ := recording(t, func(string) (int, string) {
			return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
		})
		if _, err := cSendErr.StartProgress(t.Context(), "4242", "Upload"); !errors.Is(err, channel.ErrRefused) {
			t.Errorf("StartProgress on 400 = %v; want %v", err, channel.ErrRefused)
		}
	})
}

func TestReceiveIgnoresBotAndPinnedServiceMessages(t *testing.T) {
	t.Parallel()
	pinned := telego.Update{
		UpdateID: 1,
		Message: &telego.Message{
			MessageID:     10,
			Date:          1,
			From:          &telego.User{ID: 999, IsBot: true, FirstName: "Duq"},
			Chat:          telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
			PinnedMessage: &telego.Message{MessageID: 9, Date: 1, Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate}},
		},
	}
	userPinned := telego.Update{
		UpdateID: 2,
		Message: &telego.Message{
			MessageID:     11,
			Date:          1,
			From:          &telego.User{ID: 4242, FirstName: "Owner"},
			Chat:          telego.Chat{ID: 4242, Type: telego.ChatTypePrivate},
			PinnedMessage: &telego.Message{MessageID: 9, Date: 1, Chat: telego.Chat{ID: 4242, Type: telego.ChatTypePrivate}},
		},
	}
	userMsg := privateMessage(3, 4242, "hello", nil)

	ch, _ := recording(t, updatesOf(t, pinned, userPinned, userMsg))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var got []channel.Inbound
	err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive() = %v; want context.Canceled", err)
	}
	if len(got) != 1 || got[0].Text != "hello" {
		t.Fatalf("accepted = %+v; want only [hello]", got)
	}
}
