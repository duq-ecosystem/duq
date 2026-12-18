// Package bus is the only place that knows how the processes talk over NATS: the connection, the subjects, and the
// headers.
package bus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"google.golang.org/protobuf/proto"
)

// HeaderRequestID is the header of the message envelope that carries the identifier of the user-visible action a
// message belongs to.
const HeaderRequestID = "Duq-Request-Id"

// InboxSubject is the subject of the inbox: every input that starts a turn is published to it.
const InboxSubject = "duq.inbox"

// InboxStream is the stream that keeps every input of the inbox until the core has handled it.
const InboxStream = "DUQ_INBOX"

// Connect connects to the bus at url under the client name program. The client library tries the server once
// synchronously and then keeps reconnecting with no limit; an error is returned only for an unparseable URL.
// connected is called from the library's goroutine each time a connection is established.
func Connect(url, program string, log *slog.Logger, connected func()) (*nats.Conn, error) {
	onConnect := func(*nats.Conn) {
		log.Info("bus connected")
		connected()
	}
	return nats.Connect(url,
		nats.Name(program),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ConnectHandler(onConnect),
		nats.ReconnectHandler(onConnect),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) { log.Warn("bus disconnected", "error", err) }),
		nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) { log.Error("bus error", "error", err) }),
	)
}

// DecodeEvent returns the request identifier of a stream message and unmarshals its payload into in.
func DecodeEvent(msg jetstream.Msg, in proto.Message) (requestID string, err error) {
	return decode(msg.Headers(), msg.Data(), in)
}

func decode(header nats.Header, data []byte, in proto.Message) (string, error) {
	requestID := header.Get(HeaderRequestID)
	if requestID == "" {
		return "", errors.New("missing " + HeaderRequestID)
	}
	if err := proto.Unmarshal(data, in); err != nil {
		return "", fmt.Errorf("cannot decode %s: %w", in.ProtoReflect().Descriptor().FullName(), err)
	}
	return requestID, nil
}

// message returns out as a message to subject with the request identifier.
func message(subject, requestID string, out proto.Message) (*nats.Msg, error) {
	data, err := proto.Marshal(out)
	if err != nil {
		return nil, err
	}
	msg := nats.NewMsg(subject)
	msg.Data = data
	msg.Header.Set(HeaderRequestID, requestID)
	return msg, nil
}

// PublishEvent stores out in the stream that holds subject and returns once the stream has acknowledged it.
func PublishEvent(ctx context.Context, js jetstream.JetStream, subject, requestID string, out proto.Message) error {
	msg, err := message(subject, requestID, out)
	if err != nil {
		return err
	}
	_, err = js.PublishMsg(ctx, msg)
	return err
}
