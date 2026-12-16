// Package jetstream is the inbox in the JetStream stream DUQ_INBOX.
package jetstream

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/bus"
	inboxv1 "github.com/duq-ecosystem/duq/internal/gen/duq/inbox/v1"
	"github.com/duq-ecosystem/duq/internal/inbox"
)

// streamName is the stream that keeps every input until the core has handled it.
const streamName = "DUQ_INBOX"

// consumerName is the durable consumer of the stream that the core reads.
const consumerName = "core"

// Inbox keeps inputs in the stream DUQ_INBOX.
type Inbox struct {
	js       jetstream.JetStream
	consumer jetstream.Consumer
	log      *slog.Logger
}

// New returns the inbox; it is usable once Open has returned.
func New(js jetstream.JetStream, log *slog.Logger) *Inbox {
	return &Inbox{js: js, log: log}
}

// Open creates the stream and its consumer, or brings existing ones to this configuration; it needs the bus. A
// message leaves the stream when the consumer acknowledges it, so the stream needs no age or size limit; the
// consumer is handed one message at a time.
func (b *Inbox) Open(ctx context.Context) error {
	if _, err := b.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      streamName,
		Subjects:  []string{bus.InboxSubject},
		Storage:   jetstream.FileStorage,
		Retention: jetstream.WorkQueuePolicy,
	}); err != nil {
		return err
	}
	consumer, err := b.js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:       consumerName,
		AckPolicy:     jetstream.AckExplicitPolicy,
		MaxAckPending: 1,
	})
	b.consumer = consumer
	return err
}

// Put stores the input and returns once the stream has acknowledged it.
func (b *Inbox) Put(ctx context.Context, in inbox.Input) error {
	return bus.PublishEvent(ctx, b.js, bus.InboxSubject, in.Origin, &inboxv1.Input{
		Origin:  in.Origin,
		Channel: in.Channel,
		Address: in.Address,
		User:    in.User,
		Text:    in.Text,
	})
}

// Consume hands every stored input to handle until ctx ends.
func (b *Inbox) Consume(ctx context.Context, handle func(context.Context, inbox.Input) error) error {
	failed := make(chan error, 1)
	consuming, err := b.consumer.Consume(func(msg jetstream.Msg) {
		if err := b.take(ctx, msg, handle); err != nil {
			select {
			case failed <- err:
			default:
			}
		}
	}, jetstream.ConsumeErrHandler(func(_ jetstream.ConsumeContext, err error) { b.log.Error("bus error", "error", err) }))
	if err != nil {
		return err
	}
	defer consuming.Stop()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// take hands one message to handle. A message that cannot be decoded, has no origin, or that handle refuses with
// inbox.ErrInvalid will never be handled: it is dropped with an error line, so that it does not hold back every
// input behind it. Any other error of handle is returned and leaves the message in the stream.
func (b *Inbox) take(ctx context.Context, msg jetstream.Msg, handle func(context.Context, inbox.Input) error) error {
	in, err := decode(msg)
	if err == nil {
		err = handle(ctx, in)
		if err != nil && !errors.Is(err, inbox.ErrInvalid) {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
	if err != nil {
		b.log.Error("input dropped", "request_id", in.Origin, "error", err)
		b.settled(in.Origin, msg.Term())
		return nil
	}
	b.settled(in.Origin, msg.Ack())
	return nil
}

// decode returns the input a message carries.
func decode(msg jetstream.Msg) (inbox.Input, error) {
	var m inboxv1.Input
	if _, err := bus.DecodeEvent(msg, &m); err != nil {
		return inbox.Input{}, err
	}
	in := inbox.Input{Origin: m.GetOrigin(), Channel: m.GetChannel(), Address: m.GetAddress(), User: m.GetUser(), Text: m.GetText()}
	if in.Origin == "" {
		return in, errors.New("the input has no origin")
	}
	return in, nil
}

// settled logs a failed acknowledgement or termination of the message of the input origin.
func (b *Inbox) settled(origin string, err error) {
	if err != nil {
		b.log.Error("bus error", "request_id", origin, "error", err)
	}
}
