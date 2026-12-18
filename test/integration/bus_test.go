package integration

import (
	"errors"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// respond subscribes on a subject of its own to requests of a node's information, answers each that decodes with
// the name alpha, or with the error of its decoding, and returns the subject and the request identifiers it decoded.
func respond(t *testing.T, nc *nats.Conn, fail string) (string, chan string) {
	t.Helper()
	subject := uniqueName(t, "test.bus.")
	decoded := make(chan string, 1)
	sub, err := nc.Subscribe(subject, func(msg *nats.Msg) {
		var req nodev1.InfoRequest
		requestID, err := bus.Decode(msg, &req)
		switch {
		case err != nil:
			err = bus.RespondError(msg, err.Error())
		case fail != "":
			decoded <- requestID
			err = bus.RespondError(msg, fail)
		default:
			decoded <- requestID
			err = bus.Respond(msg, &nodev1.InfoResponse{Name: "alpha"})
		}
		if err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sub.Unsubscribe(); err != nil {
			t.Error(err)
		}
	})
	return subject, decoded
}

func TestARequestIsAnsweredWithItsReplyAndCarriesItsIdentifier(t *testing.T) {
	t.Parallel()
	nc := connectBus(t)
	subject, decoded := respond(t, nc, "")

	var info nodev1.InfoResponse
	if err := bus.Request(t.Context(), nc, subject, "0123", &nodev1.InfoRequest{}, &info); err != nil {
		t.Fatal(err)
	}

	if info.GetName() != "alpha" {
		t.Errorf("the reply names %q, want alpha", info.GetName())
	}
	if id := <-decoded; id != "0123" {
		t.Errorf("the request carried the identifier %q, want 0123", id)
	}
}

func TestAFailedReplyCarriesItsCauseInTheErrorHeader(t *testing.T) {
	t.Parallel()
	nc := connectBus(t)
	subject, _ := respond(t, nc, "the node cannot tell")

	err := bus.Request(t.Context(), nc, subject, "0123", &nodev1.InfoRequest{}, &nodev1.InfoResponse{})

	var remote *bus.RemoteError
	if !errors.As(err, &remote) || remote.Cause != "the node cannot tell" {
		t.Fatalf("Request returned %v, want the remote error of the cause", err)
	}
}

func TestRequestWithoutAnIdentifierIsRefused(t *testing.T) {
	t.Parallel()
	nc := connectBus(t)
	subject, _ := respond(t, nc, "")

	reply, err := nc.RequestMsgWithContext(t.Context(), &nats.Msg{Subject: subject})
	if err != nil {
		t.Fatal(err)
	}

	if len(reply.Data) != 0 {
		t.Errorf("reply payload %x, want empty", reply.Data)
	}
	if v := reply.Header.Get(bus.HeaderError); v != "missing Duq-Request-Id" {
		t.Errorf("Duq-Error %q, want %q", v, "missing Duq-Request-Id")
	}
}

func TestUndecodableRequestIsRefused(t *testing.T) {
	t.Parallel()
	nc := connectBus(t)
	subject, _ := respond(t, nc, "")

	reply, err := nc.RequestMsgWithContext(t.Context(), &nats.Msg{
		Subject: subject, Data: []byte{0xFF, 0xFF}, Header: nats.Header{bus.HeaderRequestID: []string{"0123"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(reply.Data) != 0 {
		t.Errorf("reply payload %x, want empty", reply.Data)
	}
	if v := reply.Header.Get(bus.HeaderError); !strings.HasPrefix(v, "cannot decode duq.node.v1.InfoRequest") {
		t.Errorf("Duq-Error %q does not start with %q", v, "cannot decode duq.node.v1.InfoRequest")
	}
}
