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

// NodeNamePattern is the pattern of a node name; a name is one subject element.
const NodeNamePattern = `^[a-z0-9]+(-[a-z0-9]+)*$`

// Header names of the message envelope.
const (
	// HeaderRequestID carries the identifier of the user-visible action a request belongs to.
	HeaderRequestID = "Duq-Request-Id"
	// HeaderError is present only on a failed reply and holds its cause.
	HeaderError = "Duq-Error"
)

// NodeInfoSubject is the subject a node named name answers information requests on.
func NodeInfoSubject(name string) string {
	return "duq.node." + name + ".info"
}

// InboxSubject is the subject of the inbox: every input that starts a turn is published to it.
const InboxSubject = "duq.inbox"

// SignInProgressSubject is the subject the core publishes each step of the sign-in of its engine to.
const SignInProgressSubject = "duq.signin.progress"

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

// Decode returns the request identifier of msg and unmarshals its payload into in.
func Decode(msg *nats.Msg, in proto.Message) (requestID string, err error) {
	return decode(msg.Header, msg.Data, in)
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

// Respond replies to msg with out.
func Respond(msg *nats.Msg, out proto.Message) error {
	data, err := proto.Marshal(out)
	if err != nil {
		return err
	}
	return msg.Respond(data)
}

// RespondError replies to msg with an empty payload and the cause in the error header.
func RespondError(msg *nats.Msg, cause string) error {
	reply := nats.NewMsg(msg.Reply)
	reply.Header.Set(HeaderError, cause)
	return msg.RespondMsg(reply)
}

// RemoteError is a reply that carries the error header.
type RemoteError struct {
	Cause string
}

func (e *RemoteError) Error() string { return e.Cause }

// DecodeError is a reply whose payload does not unmarshal into the expected message.
type DecodeError struct {
	Err error
}

func (e *DecodeError) Error() string { return e.Err.Error() }

func (e *DecodeError) Unwrap() error { return e.Err }

// Request sends in to subject with the request identifier and unmarshals the reply into out. It returns
// nats.ErrNoResponders unchanged when nobody is subscribed, *RemoteError for a reply with the error header, and
// *DecodeError for a reply that does not unmarshal into out.
func Request(ctx context.Context, nc *nats.Conn, subject, requestID string, in, out proto.Message) error {
	msg, err := message(subject, requestID, in)
	if err != nil {
		return err
	}
	reply, err := nc.RequestMsgWithContext(ctx, msg)
	if err != nil {
		return err
	}
	if cause := reply.Header.Get(HeaderError); cause != "" {
		return &RemoteError{Cause: cause}
	}
	if err := proto.Unmarshal(reply.Data, out); err != nil {
		return &DecodeError{Err: err}
	}
	return nil
}

// Publish sends out to subject with the request identifier, to whoever is subscribed at that moment.
func Publish(nc *nats.Conn, subject, requestID string, out proto.Message) error {
	msg, err := message(subject, requestID, out)
	if err != nil {
		return err
	}
	return nc.PublishMsg(msg)
}

// Subscription receives the messages of one subject over a connection of its own.
type Subscription struct {
	nc  *nats.Conn
	sub *nats.Subscription
}

// Subscribe connects to the bus at url under the client name program and subscribes to subject. It fails when the bus
// cannot be reached at once.
func Subscribe(url, program, subject string) (*Subscription, error) {
	nc, err := nats.Connect(url, nats.Name(program))
	if err != nil {
		return nil, err
	}
	sub, err := nc.SubscribeSync(subject)
	if err != nil {
		nc.Close()
		return nil, err
	}
	if err := nc.Flush(); err != nil {
		nc.Close()
		return nil, err
	}
	return &Subscription{nc: nc, sub: sub}, nil
}

// Next waits for the next message of the subject and unmarshals it into out.
func (s *Subscription) Next(ctx context.Context, out proto.Message) error {
	msg, err := s.sub.NextMsgWithContext(ctx)
	if err != nil {
		return err
	}
	_, err = Decode(msg, out)
	return err
}

// Close ends the subscription and its connection.
func (s *Subscription) Close() {
	s.nc.Close()
}
