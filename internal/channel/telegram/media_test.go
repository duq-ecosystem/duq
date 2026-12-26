package telegram

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Pipeline: Telegram receives photo and document
func TestPipelineTelegramReceivesPhotoAndDocument(t *testing.T) {
	t.Parallel()

	polls := 0
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/getUpdates"):
			polls++
			if polls == 1 {
				body := `{"ok":true,"result":[` +
					`{"update_id":1,"message":{"message_id":10,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":1,"caption":"what is this?","photo":[{"file_id":"small","file_unique_id":"s1","width":90,"height":90,"file_size":100},{"file_id":"big","file_unique_id":"b1","width":800,"height":600,"file_size":5}]}},` +
					`{"update_id":2,"message":{"message_id":11,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":2,"document":{"file_id":"doc1","file_unique_id":"d1","file_name":"notes.txt","mime_type":"text/plain","file_size":5}}}` +
					`]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			<-req.Context().Done()
			return nil, req.Context().Err()
		case strings.HasSuffix(req.URL.Path, "/getFile"):
			b, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			if strings.Contains(string(b), "big") {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"file_id":"big","file_unique_id":"b1","file_path":"photos/big.jpg","file_size":5}}`)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"file_id":"doc1","file_unique_id":"d1","file_path":"docs/notes.txt","file_size":5}}`)), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/photos/big.jpg"):
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte("\xff\xd8\xff\xe0\x00"))), Header: make(http.Header)}, nil
		case strings.HasSuffix(req.URL.Path, "/docs/notes.txt"):
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("hello")), Header: make(http.Header)}, nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
		}
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var got []channel.Inbound
	if err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		if len(got) == 2 {
			cancel()
		}
		return nil
	}); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("received %d messages, want 2", len(got))
	}
	if got[0].Text != "what is this?" || len(got[0].Attachments) != 1 {
		t.Fatalf("photo inbound = %+v", got[0])
	}
	if got[0].Attachments[0].Name != "photo.jpg" || got[0].Attachments[0].MimeType != "image/jpeg" {
		t.Fatalf("photo attachment = %+v", got[0].Attachments[0])
	}
	if len(got[1].Attachments) != 1 || got[1].Attachments[0].Name != "notes.txt" || string(got[1].Attachments[0].Data) != "hello" {
		t.Fatalf("doc attachment = %+v", got[1].Attachments)
	}
}

// Pipeline: Telegram rejects oversized attachment without stopping receive
func TestPipelineTelegramRejectsOversizedAttachmentWithoutStoppingReceive(t *testing.T) {
	t.Parallel()

	polls := 0
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/getUpdates") {
			polls++
			if polls == 1 {
				body := `{"ok":true,"result":[` +
					`{"update_id":1,"message":{"message_id":1,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":1,"document":{"file_id":"huge","file_unique_id":"h1","file_name":"huge.bin","file_size":999999999}}},` +
					`{"update_id":2,"message":{"message_id":2,"from":{"id":4242,"is_bot":false,"first_name":"Danny"},"chat":{"id":4242,"type":"private"},"date":2,"text":"still alive"}}` +
					`]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{"ok":false}`)), Header: make(http.Header)}, nil
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var got []channel.Inbound
	if err := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
		got = append(got, in)
		if len(got) == 2 {
			cancel()
		}
		return nil
	}); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("received %d messages, want 2", len(got))
	}
	if got[0].AttachmentError == "" || len(got[0].Attachments) != 0 {
		t.Fatalf("oversized inbound = %+v, want AttachmentError", got[0])
	}
	if got[1].Text != "still alive" {
		t.Fatalf("second message = %+v, want text 'still alive'", got[1])
	}
}

// Pipeline: Telegram sends photo and document
func TestPipelineTelegramSendsPhotoAndDocument(t *testing.T) {
	t.Parallel()

	var paths []string
	ch := through(t, voiceRoundTripper(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)
		if strings.HasSuffix(req.URL.Path, "/sendPhoto") || strings.HasSuffix(req.URL.Path, "/sendDocument") {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":9,"chat":{"id":4242,"type":"private"},"date":2}}`)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"ok":false,"error_code":400,"description":"bad"}`)), Header: make(http.Header)}, nil
	}))

	if err := ch.SendPhoto(t.Context(), "4242", channel.Attachment{Name: "a.png", MimeType: "image/png", Data: []byte("png")}, "cap"); err != nil {
		t.Fatalf("SendPhoto() error = %v", err)
	}
	if err := ch.SendDocument(t.Context(), "4242", channel.Attachment{Name: "a.txt", MimeType: "text/plain", Data: []byte("txt")}, "doc"); err != nil {
		t.Fatalf("SendDocument() error = %v", err)
	}
	if len(paths) != 2 || !strings.HasSuffix(paths[0], "/sendPhoto") || !strings.HasSuffix(paths[1], "/sendDocument") {
		t.Fatalf("paths = %v", paths)
	}

	chBad := through(t, voiceRoundTripper(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"ok":false,"error_code":400,"description":"bad"}`)), Header: make(http.Header)}, nil
	}))
	if err := chBad.SendPhoto(t.Context(), "4242", channel.Attachment{Data: []byte("x")}, ""); !errors.Is(err, channel.ErrRefused) {
		t.Fatalf("SendPhoto(400) error = %v, want channel.ErrRefused", err)
	}
	if err := chBad.SendDocument(t.Context(), "not-a-chat", channel.Attachment{Data: []byte("x")}, ""); !errors.Is(err, channel.ErrRefused) {
		t.Fatalf("SendDocument(bad addr) error = %v, want channel.ErrRefused", err)
	}
}
