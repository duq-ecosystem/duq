package voice

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestVoiceChannelAskAndSend(t *testing.T) {
	t.Parallel()
	ch := New(slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		if err := ch.Receive(ctx, func(ctx context.Context, in channel.Inbound) error {
			_, err := ch.Send(ctx, in.Address, "echo:"+in.Text, 0)
			return err
		}); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()

	got, err := ch.Ask(ctx, "turn-1", "привет")
	if err != nil {
		t.Fatalf("Ask() error = %v", err)
	}
	if got != "echo:привет" {
		t.Fatalf("Ask() = %q, want %q", got, "echo:привет")
	}
}

func TestVoiceChannelMetadataAndEdgeCases(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	ad := Adapter()
	checked, err := ad.New(nil, "", log)
	if err != nil {
		t.Fatalf("Adapter().New() error = %v", err)
	}
	ch, ok := checked.(*Channel)
	if !ok {
		t.Fatalf("Adapter().New() returned %T, want *Channel", checked)
	}
	if ch.Name() != Name {
		t.Fatalf("Name() = %q, want %q", ch.Name(), Name)
	}
	if err := ch.Check(t.Context()); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if link, err := ch.Link(t.Context(), "u"); err != nil || link != "" {
		t.Fatalf("Link() = (%q, %v), want empty nil", link, err)
	}
	if _, err := ch.Paired(t.Context(), "u"); err == nil {
		t.Fatal("Paired() expected error")
	}
	if more, err := ch.Send(t.Context(), "unknown", "hi", 0); err != nil || more {
		t.Fatalf("Send(unknown) = (%v, %v), want (false, nil)", more, err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ch.Ask(canceled, "turn-canceled", "hi"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Ask(canceled) error = %v, want context.Canceled", err)
	}
}
