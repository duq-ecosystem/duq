package telegram

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

type voiceRoundTripper func(*http.Request) (*http.Response, error)

func (f voiceRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestTelegramInboundVoiceAndSendVoice(t *testing.T) {
	t.Parallel()

	var sentVoice bool
	polls := 0
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/getUpdates"):
			polls++
			if polls == 1 {
				body := `{"ok":true,"result":[{"update_id":1,"message":{"message_id":7,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":1,"voice":{"file_id":"f1","file_unique_id":"u1","duration":2,"mime_type":"audio/ogg","file_size":4}}}]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			<-req.Context().Done()
			return nil, req.Context().Err()
		case strings.HasSuffix(req.URL.Path, "/getFile"):
			body := `{"ok":true,"result":{"file_id":"f1","file_unique_id":"u1","file_path":"voice/f1.ogg"}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/voice/f1.ogg"):
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte("OggS"))), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/sendVoice"):
			sentVoice = true
			body := `{"ok":true,"result":{"message_id":8,"chat":{"id":4242,"type":"private"},"date":2}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
		}
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var got channel.Inbound
	err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = in
		cancel()
		return nil
	})
	if err != nil && !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("Receive() error = %v", err)
	}
	if got.Voice == nil {
		t.Fatal("expected Inbound.Voice to be populated")
	}
	if string(got.Voice.Audio) != "OggS" || got.Voice.MimeType != "audio/ogg" {
		t.Fatalf("Inbound.Voice = %+v, want OggS / audio/ogg", got.Voice)
	}

	if err := ch.SendVoice(t.Context(), "4242", []byte("OggS-reply")); err != nil {
		t.Fatalf("SendVoice() error = %v", err)
	}
	if !sentVoice {
		t.Fatal("expected /sendVoice to be called")
	}
}

func TestTelegramVoiceErrorsAndDefaults(t *testing.T) {
	t.Parallel()

	// 1. SendVoice invalid address + HTTP 400 refused.
	chSend := through(t, voiceRoundTripper(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Body:       io.NopCloser(strings.NewReader(`{"ok":false,"error_code":400,"description":"bad"}`)),
			Header:     make(http.Header),
		}, nil
	}))
	if err := chSend.SendVoice(t.Context(), "not-a-number", []byte("x")); err == nil {
		t.Fatal("SendVoice(bad addr) expected error")
	}
	if err := chSend.SendVoice(t.Context(), "4242", []byte("x")); err == nil {
		t.Fatal("SendVoice(HTTP 400) expected error")
	}

	// 2. Receive: voice file_size > maxBytes.
	chBig := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/getUpdates") {
			body := `{"ok":true,"result":[{"update_id":1,"message":{"message_id":7,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":1,"voice":{"file_id":"f1","file_unique_id":"u1","duration":2,"file_size":999999999}}}]}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
	}))
	if err := chBig.Receive(t.Context(), func(context.Context, channel.Inbound) error { return nil }); err == nil {
		t.Fatal("Receive(oversized voice) expected error")
	}

	// 3. Receive: download voice HTTP 500.
	chHTTP := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/getUpdates"):
			body := `{"ok":true,"result":[{"update_id":1,"message":{"message_id":7,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":1,"caption":"cap","voice":{"file_id":"f1","file_unique_id":"u1","duration":2,"file_size":4}}}]}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/getFile"):
			body := `{"ok":true,"result":{"file_id":"f1","file_unique_id":"u1","file_path":"voice/f1.ogg"}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		default:
			return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("err")), Header: make(http.Header)}, nil
		}
	}))
	if err := chHTTP.Receive(t.Context(), func(context.Context, channel.Inbound) error { return nil }); err == nil {
		t.Fatal("Receive(HTTP 500 download) expected error")
	}
}

func TestOggDurationSeconds(t *testing.T) {
	t.Parallel()
	// Build a minimal 2-page Ogg/Opus stream: Page 0 OpusHead (pre_skip=312) + Page 1 audio (granule=48000*5+312).
	page := func(granule uint64, body []byte) []byte {
		hdr := make([]byte, 28+len(body))
		copy(hdr[0:4], "OggS")
		binary.LittleEndian.PutUint64(hdr[6:14], granule)
		hdr[26] = 1
		hdr[27] = byte(min(len(body), 255))
		copy(hdr[28:], body)
		return hdr
	}
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[10] = 0x38
	head[11] = 0x01 // 312 LE
	ogg := append(page(0, head), page(48000*5+312, []byte{1, 2, 3})...)
	if got := oggDurationSeconds(ogg); got != 5 {
		t.Fatalf("oggDurationSeconds() = %d, want 5", got)
	}
	if got := oggDurationSeconds([]byte("not-ogg")); got != 0 {
		t.Fatalf("oggDurationSeconds(invalid) = %d, want 0", got)
	}
}
