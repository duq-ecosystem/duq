// Package link is the core's side of the link a node opens: the gRPC service duq.node.v1.LinkService, and the port
// nodes on the streams of the connected nodes.
package link

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

var namePattern = regexp.MustCompile(nodes.NamePattern)

// errDisconnected is the error of a request whose stream ended before the node answered.
var errDisconnected = &nodes.RemoteError{Cause: "node disconnected"}

// errRefused ends the stream of a node whose name or key the core does not accept.
var errRefused = status.Error(codes.Unauthenticated, "the node's name or key is refused")

// Link serves the streams of the nodes and asks the nodes through them.
type Link struct {
	nodev1.UnimplementedLinkServiceServer

	store secrets.Store

	mu      sync.Mutex
	streams map[string]*stream
}

var _ nodes.Nodes = (*Link)(nil)

// New returns the link that checks a node's key against store.
func New(store secrets.Store) *Link {
	return &Link{store: store, streams: map[string]*stream{}}
}

// stream is the stream of one connected node.
type stream struct {
	// send guards the sending side of server, which takes one sender at a time.
	send   sync.Mutex
	server nodev1.LinkService_ConnectServer

	mu sync.Mutex
	// pending holds the channel of every waiting request by its identifier, to which its result frame goes.
	pending map[string]chan *nodev1.ConnectRequest

	// replaced is closed when a newer stream of the same name is accepted.
	replaced chan struct{}
	// ended is closed when the stream has ended.
	ended chan struct{}
}

// Connect serves the stream of a node until the node ends it or a newer stream of its name replaces it.
func (l *Link) Connect(server nodev1.LinkService_ConnectServer) error {
	name, err := l.authenticate(server.Context())
	if err != nil {
		return err
	}
	s := &stream{server: server, pending: map[string]chan *nodev1.ConnectRequest{}, replaced: make(chan struct{}),
		ended: make(chan struct{})}
	s.send.Lock()
	l.mu.Lock()
	if older, ok := l.streams[name]; ok {
		close(older.replaced)
	}
	l.streams[name] = s
	l.mu.Unlock()
	defer l.remove(name, s)
	defer close(s.ended)
	err = server.Send(&nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Welcome{Welcome: &nodev1.Welcome{}}})
	s.send.Unlock()
	if err != nil {
		return err
	}
	received := make(chan error, 1)
	go func() { received <- s.receive() }()
	select {
	case err := <-received:
		return err
	case <-s.replaced:
		return nil
	}
}

// receive delivers the results the node sends until it ends the stream.
func (s *stream) receive() error {
	for {
		frame, err := s.server.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.deliver(frame); err != nil {
			return err
		}
	}
}

// remove forgets s when it is still the stream of name.
func (l *Link) remove(name string, s *stream) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.streams[name] == s {
		delete(l.streams, name)
	}
}

// Info asks the node name on its stream and waits for its result, or for the end of the stream.
func (l *Link) Info(ctx context.Context, name, requestID string) (nodes.Info, error) {
	result, err := l.ask(ctx, name, requestID, &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Info{
		Info: &nodev1.InfoCall{RequestId: requestID, Request: &nodev1.InfoRequest{}},
	}})
	if err != nil {
		return nodes.Info{}, err
	}
	return info(result.GetInfoResult())
}

// SwitchEngine asks the node name on its stream to switch the engine of its installation and waits for its result,
// or for the end of the stream.
func (l *Link) SwitchEngine(ctx context.Context, name, requestID, engine string) error {
	result, err := l.ask(ctx, name, requestID, &nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_EngineSwitch{
		EngineSwitch: &nodev1.EngineSwitchCall{RequestId: requestID, Engine: engine},
	}})
	if err != nil {
		return err
	}
	if cause := result.GetEngineSwitchResult().GetError(); cause != "" {
		return &nodes.RemoteError{Cause: cause}
	}
	return nil
}

// ask sends call, the request requestID, on the stream of the node name and waits for the frame of its result, the
// end of the stream, or the end of ctx.
func (l *Link) ask(ctx context.Context, name, requestID string, call *nodev1.ConnectResponse) (*nodev1.ConnectRequest, error) {
	l.mu.Lock()
	s, ok := l.streams[name]
	l.mu.Unlock()
	if !ok {
		return nil, nodes.ErrNotConnected
	}
	result := make(chan *nodev1.ConnectRequest, 1)
	s.mu.Lock()
	_, waiting := s.pending[requestID]
	if !waiting {
		s.pending[requestID] = result
	}
	s.mu.Unlock()
	if waiting {
		return nil, fmt.Errorf("the request %s waits already", requestID)
	}
	defer s.forget(requestID)
	s.send.Lock()
	err := s.server.Send(call)
	s.send.Unlock()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errDisconnected, err)
	}
	select {
	case r := <-result:
		return r, nil
	case <-s.ended:
		return nil, errDisconnected
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// info returns the information of a node's result, or its error.
func info(result *nodev1.InfoResult) (nodes.Info, error) {
	switch r := result.GetResult().(type) {
	case *nodev1.InfoResult_Response:
		return nodes.Info{Name: r.Response.GetName(), Version: r.Response.GetVersion()}, nil
	case *nodev1.InfoResult_Error:
		return nodes.Info{}, &nodes.RemoteError{Cause: r.Error}
	default:
		return nodes.Info{}, &nodes.RemoteError{Cause: "empty reply"}
	}
}

// forget removes the waiting request requestID.
func (s *stream) forget(requestID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pending, requestID)
}

// deliver hands frame to the request that waits for it, by the request identifier of the result it carries. A frame
// of no known kind, or a result no request waits for, is an error.
func (s *stream) deliver(frame *nodev1.ConnectRequest) error {
	var requestID string
	switch f := frame.GetFrame().(type) {
	case *nodev1.ConnectRequest_InfoResult:
		requestID = f.InfoResult.GetRequestId()
	case *nodev1.ConnectRequest_EngineSwitchResult:
		requestID = f.EngineSwitchResult.GetRequestId()
	default:
		return errors.New("a frame of no known kind")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	waiter, ok := s.pending[requestID]
	if !ok {
		return fmt.Errorf("a result of the request %s, which no request waits for", requestID)
	}
	delete(s.pending, requestID)
	waiter <- frame
	return nil
}

// authenticate returns the name of the node that opened the stream of ctx. The name must match the node name
// pattern, and the SHA-256 of the key must equal the one kept under node/<name>; otherwise the error has the status
// Unauthenticated.
func (l *Link) authenticate(ctx context.Context) (string, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	name := first(md.Get("duq-node-name"))
	key, bearer := strings.CutPrefix(first(md.Get("authorization")), "Bearer ")
	if !bearer || !namePattern.MatchString(name) {
		return "", errRefused
	}
	kept, err := l.store.Get(ctx, SecretName(name))
	if errors.Is(err, secrets.ErrNotFound) {
		return "", errRefused
	}
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(Hash(key)), []byte(kept)) != 1 {
		return "", errRefused
	}
	return name, nil
}

// SecretName is the name under which the store of secrets keeps the hash of the key of the node name.
func SecretName(name string) string {
	return "node/" + name
}

// Hash is what the store of secrets keeps of a node's key: the SHA-256 of its text, as lowercase hexadecimal digits.
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// first returns the first of values, or the empty string.
func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
