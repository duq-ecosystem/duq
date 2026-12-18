// Package nodes is the gateway's side of the node link: the LinkService a node keeps its stream on, the bus responder
// that hands the core's requests to a connected node, and the keeping of a node's key.
package nodes

import (
	"context"
	"crypto/subtle"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// Reader reads the value kept under a name; found is false when there is none.
type Reader interface {
	Lookup(ctx context.Context, name string) (value string, found bool, err error)
}

// Responder answers one bus request with the payload of the reply, or with an error whose text is the reply's
// Duq-Error. It is safe for concurrent use and may be called after its subscription is removed.
type Responder func(requestID string, payload []byte) ([]byte, error)

// Subscription is a responder's subscription to a subject.
type Subscription interface {
	Unsubscribe() error
}

// Bus subscribes a responder to a subject.
type Bus interface {
	Subscribe(subject string, respond Responder) (Subscription, error)
}

// Server is the LinkService: it accepts the stream of a node whose key is the one kept for its name and answers the
// node's information subject on the bus through it.
type Server struct {
	nodev1.UnimplementedLinkServiceServer

	keys  Reader
	bus   Bus
	mu    sync.Mutex
	links map[string]*link
}

// NewServer returns the LinkService that checks keys against the hashes in keys and responds on b.
func NewServer(keys Reader, b Bus) *Server {
	return &Server{keys: keys, bus: b, links: map[string]*link{}}
}

// Connect serves the stream of one node until it ends or a newer stream of the same name replaces it.
func (s *Server) Connect(stream grpc.BidiStreamingServer[nodev1.ConnectRequest, nodev1.ConnectResponse]) (err error) {
	name, err := s.authenticate(stream.Context())
	if err != nil {
		return err
	}
	l := newLink(stream)
	s.replace(name, l)
	defer s.release(name, l)
	sub, err := s.bus.Subscribe(bus.NodeInfoSubject(name), l.respond)
	if err != nil {
		l.close()
		return err
	}
	defer func() {
		if unsubscribeErr := sub.Unsubscribe(); unsubscribeErr != nil && err == nil {
			err = unsubscribeErr
		}
		l.close()
	}()
	return l.serve()
}

// authenticate returns the node's name when the call names a valid node and presents the key whose hash is kept for
// it.
func (s *Server) authenticate(ctx context.Context) (string, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	names, auth := md.Get("duq-node-name"), md.Get("authorization")
	if len(names) != 1 || len(auth) != 1 || !nodeName.MatchString(names[0]) {
		return "", refused()
	}
	key, ok := strings.CutPrefix(auth[0], "Bearer ")
	if !ok {
		return "", refused()
	}
	kept, found, err := s.keys.Lookup(ctx, secretName(names[0]))
	if err != nil {
		return "", fmt.Errorf("read the key of the node %s: %w", names[0], err)
	}
	if !found || subtle.ConstantTimeCompare([]byte(hash(key)), []byte(kept)) != 1 {
		return "", refused()
	}
	return names[0], nil
}

func refused() error {
	return status.Error(codes.Unauthenticated, "unknown node or wrong key")
}

// replace makes l the stream of name; an older stream of name is ended, and replace returns once it has given up its
// subscription.
func (s *Server) replace(name string, l *link) {
	s.mu.Lock()
	older := s.links[name]
	s.links[name] = l
	s.mu.Unlock()
	if older != nil {
		older.replace()
		<-older.done
	}
}

// release forgets l as the stream of name unless a newer stream has replaced it, and marks l done.
func (s *Server) release(name string, l *link) {
	s.mu.Lock()
	if s.links[name] == l {
		delete(s.links, name)
	}
	s.mu.Unlock()
	close(l.done)
}
