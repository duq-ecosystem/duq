// Package link is the core's side of the tunnels the nodes open: the tunnel service of grpctunnel, the check of a
// node's key, and the port nodes as a client of NodeService over the tunnel of a node's name.
package link

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// errDisconnected is the error of a request whose tunnel ended before the node answered.
var errDisconnected = &nodes.RemoteError{Cause: "node disconnected"}

// errRefused ends the tunnel of a node whose name or key the core does not accept.
var errRefused = status.Error(codes.Unauthenticated, "the node's name or key is refused")

// Keys is where the link reads the hash of a node's key, kept under secrets.Node of its name.
type Keys interface {
	// Get returns the value kept under name, or secrets.ErrNotFound.
	Get(ctx context.Context, name string) (string, error)
}

// Link accepts the tunnels of the nodes and asks the nodes through them.
type Link struct {
	keys    Keys
	tunnels *grpctunnel.TunnelServiceHandler

	mu sync.Mutex
	// kept holds the latest tunnel of every name.
	kept map[string]grpctunnel.TunnelChannel
}

var _ nodes.Nodes = (*Link)(nil)

// New returns the link that checks a node's key against keys.
func New(keys Keys) *Link {
	l := &Link{keys: keys, kept: map[string]grpctunnel.TunnelChannel{}}
	l.tunnels = grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		AffinityKey:         func(ch grpctunnel.TunnelChannel) any { return name(ch.Context()) },
		OnReverseTunnelOpen: l.accept,
	})
	return l
}

// Service is the description and the implementation of the tunnel service the nodes open their tunnels on, for the
// RegisterService of a server.
func (l *Link) Service() (*grpc.ServiceDesc, any) {
	return &tunnelpb.TunnelService_ServiceDesc, l.tunnels.Service()
}

// accept closes the tunnel kept for the name of ch, keeps ch, and tells the node it is accepted; a tunnel whose node
// fails that call is closed.
func (l *Link) accept(ch grpctunnel.TunnelChannel) {
	n := name(ch.Context())
	l.mu.Lock()
	if older, ok := l.kept[n]; ok {
		older.Close()
	}
	l.kept[n] = ch
	l.mu.Unlock()
	if _, err := nodev1.NewNodeServiceClient(ch).Accepted(ch.Context(), &nodev1.AcceptedRequest{}); err != nil {
		ch.Close()
	}
}

// Version asks the node name for the version it runs over its tunnel.
func (l *Link) Version(ctx context.Context, name nodes.Name, requestID string) (string, error) {
	client, err := l.client(name)
	if err != nil {
		return "", err
	}
	info, err := client.Info(ctx, &nodev1.InfoRequest{RequestId: requestID})
	if err != nil {
		return "", answered(ctx, err)
	}
	return info.GetVersion(), nil
}

// SwitchEngine asks the node name over its tunnel to switch the engine of its installation.
func (l *Link) SwitchEngine(ctx context.Context, name nodes.Name, requestID, engine string) error {
	client, err := l.client(name)
	if err != nil {
		return err
	}
	if _, err := client.SwitchEngine(ctx, &nodev1.SwitchEngineRequest{RequestId: requestID, Engine: engine}); err != nil {
		return answered(ctx, err)
	}
	return nil
}

// client is the client of the service of the node name over its tunnel, or nodes.ErrNotConnected.
func (l *Link) client(name nodes.Name) (nodev1.NodeServiceClient, error) {
	tunnel := l.tunnels.KeyAsChannel(name.String())
	if !tunnel.Ready() {
		return nil, nodes.ErrNotConnected
	}
	return nodev1.NewNodeServiceClient(tunnel), nil
}

// answered is the error of a call that failed: the error of ctx when it ended, the end of the tunnel for the status
// Canceled, nodes.ErrNotConnected for Unavailable, no tunnel at the call, and a nodes.RemoteError with the status's
// text for any other, what the node's side answered.
func answered(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch code := status.Code(err); {
	case code == codes.Canceled:
		return fmt.Errorf("%w: %w", errDisconnected, err)
	case code == codes.Unavailable:
		return nodes.ErrNotConnected
	default:
		return &nodes.RemoteError{Cause: status.Convert(err).Message()}
	}
}

// Authenticate is the stream interceptor of the server the nodes open their tunnels on. The name must be a
// nodes.Name and the key a nodes.Key whose hash equals the one kept under node/<name>; otherwise the stream ends with
// the status Unauthenticated before it reaches handler.
func (l *Link) Authenticate(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	ctx := ss.Context()
	md, _ := metadata.FromIncomingContext(ctx)
	text, bearer := strings.CutPrefix(first(md.Get(tunnel.KeyHeader)), tunnel.KeyScheme)
	n, nameErr := nodes.ParseName(name(ctx))
	key, keyErr := nodes.ParseKey(text)
	if !bearer || nameErr != nil || keyErr != nil {
		return errRefused
	}
	kept, err := l.keys.Get(ctx, secrets.Node(n.String()))
	if errors.Is(err, secrets.ErrNotFound) {
		return errRefused
	}
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(key.Hash()), []byte(kept)) != 1 {
		return errRefused
	}
	return handler(srv, ss)
}

// name is the name a node gave in the metadata of the stream of ctx.
func name(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	return first(md.Get(tunnel.NameHeader))
}

// first returns the first of values, or the empty string.
func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
