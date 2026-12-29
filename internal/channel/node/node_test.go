package node_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
)

func TestNodeChannelEnqueueReceiveAndSend(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	mem.ConverseStarted = true
	log := slog.New(slog.DiscardHandler)
	ch := node.New(mem, log)

	if ch.Name() != "node" {
		t.Fatalf("Name() = %q, want %q", ch.Name(), "node")
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	got := make(chan channel.Inbound, 1)
	recvErr := make(chan error, 1)
	go func() {
		recvErr <- ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
			got <- in
			return nil
		})
	}()

	if err := ch.Enqueue(ctx, "turn-1", "laptop", "check disk space"); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	in := <-got
	if in.ID != "turn-1" || in.Sender != "owner" || in.Address != "laptop" || in.Text != "check disk space" || !in.Delegated {
		t.Fatalf("Inbound = %+v", in)
	}

	more, err := ch.Send(ctx, "laptop", "Disk is 42% full.", 0)
	if err != nil || more {
		t.Fatalf("Send(0) = (%v, %v), want (false, nil)", more, err)
	}
	if len(mem.Conversed) != 1 || mem.Conversed[0].Node != "laptop" || mem.Conversed[0].Prompt != "Disk is 42% full." {
		t.Fatalf("Conversed = %+v", mem.Conversed)
	}

	// part > 0 is a no-op.
	more, err = ch.Send(ctx, "laptop", "ignored", 1)
	if err != nil || more {
		t.Fatalf("Send(1) = (%v, %v), want (false, nil)", more, err)
	}
	if len(mem.Conversed) != 1 {
		t.Fatalf("Conversed len = %d, want 1", len(mem.Conversed))
	}

	cancel()
	if err := <-recvErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive err = %v, want context.Canceled", err)
	}
}

// Pipeline: Offline, nil speech, transient error, and suppressed voice return (false, error) so the core triggers send.failed.
func TestNodeChannelSendFailuresTriggerSendFailed(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)

	// nil speech
	chNil := node.New(nil, log)
	if more, err := chNil.Send(t.Context(), "kitchen", "hi", 0); err == nil || more {
		t.Fatalf("nil speech Send = (%v, %v), want (false, error)", more, err)
	}

	// offline node (started = false)
	mem := speechtest.New()
	mem.ConverseStarted = false
	chOffline := node.New(mem, log)
	if more, err := chOffline.Send(t.Context(), "kitchen", "hi", 0); err == nil || more {
		t.Fatalf("offline Send = (%v, %v), want (false, error)", more, err)
	}

	// transient Converse error while ctx is alive -> error
	mem.ConverseErr = errors.New("node unreachable")
	if more, err := chOffline.Send(t.Context(), "kitchen", "hi", 0); err == nil || more {
		t.Fatalf("transient err Send = (%v, %v), want (false, error)", more, err)
	}

	// canceled ctx -> returns err
	mem.ConverseErr = context.Canceled
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := chOffline.Send(ctx, "kitchen", "hi", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ctx Send err = %v, want context.Canceled", err)
	}
}

func TestNodeChannelReceiveAcceptError(t *testing.T) {
	t.Parallel()
	ch := node.New(nil, nil)
	boom := errors.New("accept boom")
	recvErr := make(chan error, 1)
	go func() {
		recvErr <- ch.Receive(t.Context(), func(context.Context, channel.Inbound) error {
			return boom
		})
	}()

	if err := ch.Enqueue(t.Context(), "1", "laptop", "hi"); !errors.Is(err, boom) {
		t.Fatalf("Enqueue err = %v, want %v", err, boom)
	}
	if err := <-recvErr; !errors.Is(err, boom) {
		t.Fatalf("Receive err = %v, want %v", err, boom)
	}
}

func TestNodeChannelEnqueueCanceled(t *testing.T) {
	t.Parallel()
	ch := node.New(nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ch.Enqueue(ctx, "1", "laptop", "hi"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Enqueue canceled err = %v, want context.Canceled", err)
	}
}

func TestNodeChannelEnqueueInboundAndMediaSender(t *testing.T) {
	t.Parallel()
	ch := node.New(nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	got := make(chan channel.Inbound, 1)
	go func() {
		if rErr := ch.Receive(ctx, func(_ context.Context, in channel.Inbound) error {
			got <- in
			return nil
		}); rErr != nil && !errors.Is(rErr, context.Canceled) {
			t.Error(rErr)
		}
	}()

	err := ch.EnqueueInbound(ctx, channel.Inbound{
		ID:       "hud-1",
		Address:  "laptop",
		Modality: "text",
		Text:     "see photo",
		Attachments: []channel.Attachment{{
			Name:     "shot.png",
			MimeType: "image/png",
			Data:     []byte("png"),
		}},
	})
	if err != nil {
		t.Fatalf("EnqueueInbound: %v", err)
	}
	in := <-got
	if in.Sender != "owner" || in.Modality != "text" || len(in.Attachments) != 1 || in.Attachments[0].Name != "shot.png" {
		t.Fatalf("got inbound = %+v", in)
	}
	if err := ch.SendPhoto(ctx, "laptop", channel.Attachment{Name: "a.png"}, "cap"); err != nil {
		t.Fatalf("SendPhoto: %v", err)
	}
	if err := ch.SendDocument(ctx, "laptop", channel.Attachment{Name: "a.pdf"}, "cap"); err != nil {
		t.Fatalf("SendDocument: %v", err)
	}
}

func TestNodeChannelSuppressAndResumeVoiceOnHangUp(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	mem.ConverseStarted = true
	ch := node.New(mem, slog.New(slog.DiscardHandler))

	var nilCh *node.Channel
	nilCh.SuppressVoice("phone")
	nilCh.ResumeVoice("phone")
	ch.SuppressVoice("")
	ch.ResumeVoice("")

	ch.SuppressVoice("phone")
	if more, err := ch.Send(t.Context(), "phone", "Background task finished after hang up.", 0); err == nil || more {
		t.Fatalf("Send while suppressed = (%v, %v), want (false, error)", more, err)
	}
	if len(mem.Conversed) != 0 {
		t.Fatalf("expected Speech.Converse suppressed after hang up, got %+v", mem.Conversed)
	}

	// Other nodes remain unaffected.
	if _, err := ch.Send(t.Context(), "laptop", "Laptop reply.", 0); err != nil {
		t.Fatalf("Send laptop: %v", err)
	}
	if len(mem.Conversed) != 1 || mem.Conversed[0].Node != "laptop" {
		t.Fatalf("Conversed = %+v", mem.Conversed)
	}

	ch.ResumeVoice("phone")
	if _, err := ch.Send(t.Context(), "phone", "New call reply.", 0); err != nil {
		t.Fatalf("Send after ResumeVoice: %v", err)
	}
	if len(mem.Conversed) != 2 || mem.Conversed[1].Node != "phone" {
		t.Fatalf("Conversed after ResumeVoice = %+v", mem.Conversed)
	}
}
