package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"
	natsjs "github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/bus"
	inboxv1 "github.com/duq-ecosystem/duq/internal/gen/duq/inbox/v1"
)

// stored publishes msg to a stream and a subject of its own, which is deleted when the test ends, and returns the
// message as the stream delivers it.
func stored(t *testing.T, msg *nats.Msg) natsjs.Msg {
	t.Helper()
	js := newJetStream(t)
	stream := uniqueName(t, "TEST_BUS_")
	msg.Subject = "test.bus." + stream
	if _, err := js.CreateStream(t.Context(), natsjs.StreamConfig{Name: stream, Subjects: []string{msg.Subject}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := js.DeleteStream(context.Background(), stream); err != nil {
			t.Error(err)
		}
	})
	if _, err := js.PublishMsg(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	consumer, err := js.CreateConsumer(t.Context(), stream, natsjs.ConsumerConfig{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := consumer.Next()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRequestWithoutAnIdentifierIsRefused(t *testing.T) {
	t.Parallel()
	_, err := bus.DecodeEvent(stored(t, nats.NewMsg("")), &inboxv1.Input{})

	if err == nil || err.Error() != "missing Duq-Request-Id" {
		t.Errorf("decoding returned %v, want missing Duq-Request-Id", err)
	}
}

func TestUndecodableRequestIsRefused(t *testing.T) {
	t.Parallel()
	msg := nats.NewMsg("")
	msg.Data = []byte{0xFF, 0xFF}
	msg.Header.Set(bus.HeaderRequestID, "0123")

	_, err := bus.DecodeEvent(stored(t, msg), &inboxv1.Input{})

	if err == nil || !strings.HasPrefix(err.Error(), "cannot decode duq.inbox.v1.") {
		t.Errorf("decoding returned %v, want an error that starts with %q", err, "cannot decode duq.inbox.v1.")
	}
}
